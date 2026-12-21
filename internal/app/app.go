package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"path/filepath"
	"time"

	"nadi-agent/internal/config"
	"nadi-agent/internal/control"
	"nadi-agent/internal/identity"
	"nadi-agent/internal/logdedupe"
	"nadi-agent/internal/nginxlogs"
	"nadi-agent/internal/servermetrics"
	"nadi-agent/internal/spool"
	"nadi-agent/internal/state"
	"nadi-agent/internal/telemetry"
)

type App struct {
	config             config.Config
	logger             *slog.Logger
	controlHTTP        *control.Client
	serverMetrics      *servermetrics.Collector
	nginxErrorLogs     *nginxlogs.Collector
	logDedupe          *logdedupe.Store
	telemetrySpool     *spool.Store
	telemetrySender    *telemetry.Sender
	centralLogsEnabled bool
}

func New(cfg config.Config, logger *slog.Logger) *App {
	return &App{
		config: cfg,
		logger: logger,
		controlHTTP: control.NewClient(
			cfg.CentralURL,
			cfg.HTTPTimeout,
		),
		serverMetrics: servermetrics.NewCollector(),
	}
}

func (a *App) Run(ctx context.Context) error {
	store, err := state.Open(a.config.StateDir)
	if err != nil {
		return fmt.Errorf("initialize local state: %w", err)
	}
	defer store.Close()

	telemetrySpool, err := spool.Open(filepath.Join(filepath.Dir(a.config.StateDir), "spool"), spool.DefaultMaxBytes, spool.DefaultMaxRecords)
	if err != nil {
		return fmt.Errorf("initialize telemetry spool: %w", err)
	}
	a.telemetrySpool = telemetrySpool

	logDedupe, err := logdedupe.Open(filepath.Join(a.config.StateDir, "log-dedupe"))
	if err != nil {
		return fmt.Errorf("initialize durable host log fingerprint state: %w", err)
	}
	a.logDedupe = logDedupe

	nginxLogPath := ""
	if a.config.SystemLogTelemetryEnabled {
		nginxLogPath = a.config.NginxErrorLogPath
	}
	nginxErrorLogs, err := nginxlogs.NewDurableCollector(
		nginxLogPath,
		filepath.Join(a.config.StateDir, "nginx-error-log-cursor.json"),
		nginxlogs.DefaultMaximumBytes,
		nginxlogs.DefaultMaximumEntries,
	)
	if err != nil {
		return fmt.Errorf("initialize Nginx error log collector: %w", err)
	}
	a.nginxErrorLogs = nginxErrorLogs

	telemetrySender, err := telemetry.NewSender(
		a.config.CentralURL,
		filepath.Join(filepath.Dir(a.config.StateDir), "spool", "telemetry-delivery"),
		a.config.HTTPTimeout,
	)
	if err != nil {
		return fmt.Errorf("initialize Central telemetry sender: %w", err)
	}
	a.telemetrySender = telemetrySender

	agentState, err := identity.Ensure(store)
	if err != nil {
		return fmt.Errorf("initialize agent identity: %w", err)
	}

	a.logger.Info(
		"NADI Agent core started",
		"agent_instance_id", agentState.AgentInstanceID,
		"hostname", agentState.Hostname,
		"enrollment_status", agentState.EnrollmentStatus,
		"central_url", a.config.CentralURL,
		"poll_interval_seconds", int(a.config.PollInterval.Seconds()),
	)
	a.logger.Info(
		"Agent identity and local state initialized",
		"state_dir", a.config.StateDir,
	)

	a.controlHTTP.SetPollURL(agentState.ControlPollURL)
	a.controlHTTP.SetAgentInstanceID(agentState.AgentInstanceID)
	if agentState.PollIntervalSeconds > 0 {
		a.config.PollInterval = time.Duration(agentState.PollIntervalSeconds) * time.Second
	}

	return a.runControlPoll(ctx, store, agentState)
}

func (a *App) runControlPoll(ctx context.Context, store *state.Store, agentState state.State) error {
	backoff := time.Second
	const maximumBackoff = 5 * time.Minute

	for {
		if ctx.Err() != nil {
			break
		}

		pollImmediately := false
		pollData, err := a.controlHTTP.Poll(ctx)
		if err != nil {
			if ctx.Err() != nil {
				break
			}

			delay := jitter(backoff)
			a.logger.Error(
				"Central Control Poll failed; retry scheduled",
				"error", err,
				"retry_in_seconds", int(delay.Seconds()),
			)
			if !wait(ctx, delay) {
				break
			}

			backoff *= 2
			if backoff > maximumBackoff {
				backoff = maximumBackoff
			}
			continue
		}

		backoff = time.Second
		if pollData.Agent.ID != agentState.CentralAgentID || pollData.Agent.AgentInstanceID != agentState.AgentInstanceID {
			a.logger.Error("Control Poll identity mismatch; response ignored", "central_agent_id", pollData.Agent.ID, "agent_instance_id", pollData.Agent.AgentInstanceID)
			if !wait(ctx, jitter(backoff)) {
				break
			}
			continue
		}

		a.centralLogsEnabled = pollData.Telemetry.LogsEnabled

		a.logger.Info(
			"Central Control Poll succeeded",
			"central_agent_id", pollData.Agent.ID,
			"applications_received", len(pollData.Applications),
			"commands_received", len(pollData.Commands),
		)

		// Agent Core is exclusively responsible for host telemetry. Laravel
		// application telemetry is produced independently by NADI Laravel Agent.
		serverMetricsAllowed, gateDecisions := a.evaluateRuntimeGates(agentState, pollData, time.Now().UTC())
		if serverMetricsAllowed {
			a.collectServerMetrics(agentState)
		} else {
			a.serverMetrics.Reset()
			a.logger.Debug("Server collection remains stopped while Agent Core approval gate is closed; durable spool is retained")
		}
		if a.config.SystemLogTelemetryEnabled && a.centralLogsEnabled && serverStreamAllowed(gateDecisions, "nginx_error_logs") {
			a.collectNginxErrorLogs(agentState)
		}
		if err := a.deliverTelemetry(ctx, agentState, serverMetricsAllowed, gateDecisions); err != nil {
			if errors.Is(err, ErrControlPollRequired) {
				pollImmediately = true
				a.logger.Warn("Central returned HTTP 410 for telemetry scope; Control Poll will be refreshed immediately")
			} else {
				a.logger.Warn("Central telemetry delivery remains pending; local spool is retained", "error", err)
			}
		}

		if len(pollData.Commands) > 0 {
			a.logger.Warn(
				"Central delivered commands; command execution is disabled in this Agent milestone",
				"commands_received", len(pollData.Commands),
			)
		}

		if !pollImmediately && !wait(ctx, a.config.PollInterval) {
			break
		}
	}

	a.logger.Info("NADI Agent core is shutting down")
	a.controlHTTP.HTTP.CloseIdleConnections()
	return nil
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func jitter(duration time.Duration) time.Duration {
	factor := 0.5 + rand.Float64()
	return time.Duration(float64(duration) * factor)
}

func (a *App) collectServerMetrics(agentState state.State) {
	snapshot, err := a.serverMetrics.Collect(time.Now().UTC())
	if err != nil {
		a.logger.Error("Server metrics collection failed", "server_id", agentState.CentralServerID, "error", err)
		return
	}

	record, err := a.telemetrySpool.Append(agentState.CentralServerID, agentState.CentralAgentID, snapshot)
	if err != nil {
		a.logger.Error("Server metrics could not be persisted to the bounded telemetry spool", "server_id", agentState.CentralServerID, "error", err)
		return
	}

	a.logger.Info(
		"Server metrics collected and queued locally",
		"event_id", record.EventID,
		"server_id", record.ServerID,
		"timestamp", snapshot.Timestamp,
		"spool_event_type", record.EventType,
	)
}
