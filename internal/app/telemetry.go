package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/logtelemetry"
	"nadi-agent/internal/state"
	"nadi-agent/internal/telemetry"
)

var ErrControlPollRequired = errors.New("Central returned HTTP 410; refresh Control Poll immediately")

func (a *App) deliverTelemetry(
	ctx context.Context,
	agentState state.State,
	serverMetricsAllowed bool,
	decisions map[string]activation.GateDecision,
) error {
	pendingSources, hasPending, err := a.telemetrySender.PendingSources()
	if err != nil {
		return fmt.Errorf("inspect pending Central telemetry batch: %w", err)
	}
	if hasPending {
		for _, source := range pendingSources {
			if source.Kind != "server" ||
				(source.Stream == "nginx_error_logs" &&
					(!a.config.SystemLogTelemetryEnabled || !a.logTelemetryAllowed())) ||
				!serverStreamAllowed(decisions, source.Stream) {
				if err := a.telemetrySender.PurgePending(); err != nil {
					return fmt.Errorf("purge telemetry outside the Agent Core host approval scope: %w", err)
				}
				return nil
			}
		}
	}

	inputs := make([]telemetry.InputRecord, 0, telemetry.MaximumBatchRecords)
	serverLogsAllowed := a.config.SystemLogTelemetryEnabled &&
		a.logTelemetryAllowed() &&
		serverStreamAllowed(decisions, "nginx_error_logs")

	if serverMetricsAllowed || serverLogsAllowed {
		records, err := a.telemetrySpool.ReadBatch(10000)
		if err != nil {
			return fmt.Errorf("read host telemetry spool: %w", err)
		}

	recordLoop:
		for _, record := range records {
			if len(inputs) >= telemetry.MaximumBatchRecords {
				break
			}

			switch record.EventType {
			case "server_metrics":
				if !serverMetricsAllowed {
					continue
				}
				if len(inputs)+2 > telemetry.MaximumBatchRecords {
					break recordLoop
				}

				data, err := json.Marshal(record.Payload)
				if err != nil {
					return fmt.Errorf("encode server metrics snapshot: %w", err)
				}
				inputs = append(inputs, telemetry.InputRecord{
					Stream:      "server_metrics",
					ObservedAt:  record.Timestamp,
					CollectedAt: record.Timestamp,
					Data:        data,
					Source: telemetry.Source{
						Kind:    "server",
						EventID: record.EventID,
					},
				})

				nginxData, err := json.Marshal(record.Payload.Nginx)
				if err != nil {
					return fmt.Errorf("encode Nginx metrics snapshot: %w", err)
				}
				inputs = append(inputs, telemetry.InputRecord{
					Stream:      "nginx_metrics",
					ObservedAt:  record.Timestamp,
					CollectedAt: record.Timestamp,
					Data:        nginxData,
					Source: telemetry.Source{
						Kind:    "server",
						EventID: record.EventID,
					},
				})

			case "nginx_error_logs":
				if !serverLogsAllowed {
					continue
				}

				if len(inputs)+len(record.Payload.NginxErrorLogs) > telemetry.MaximumBatchRecords {
					break recordLoop
				}

				for index, entry := range record.Payload.NginxErrorLogs {
					raw, err := json.Marshal(entry)
					if err != nil {
						return fmt.Errorf("encode Nginx error log entry %d: %w", index, err)
					}

					normalized, err := logtelemetry.NormalizeNginxErrorLog(raw)
					if err != nil {
						return fmt.Errorf("validate Nginx error log entry %d: %w", index, err)
					}

					inputs = append(inputs, telemetry.InputRecord{
						Stream:      "nginx_error_logs",
						ObservedAt:  entry.Timestamp,
						CollectedAt: record.Timestamp,
						Data:        normalized,
						Source: telemetry.Source{
							Kind:    "server",
							EventID: record.EventID,
						},
					})
				}

			default:
				return fmt.Errorf("unsupported host telemetry spool event type %q", record.EventType)
			}
		}
	}

	acknowledged, err := a.telemetrySender.Send(
		ctx,
		agentState.CentralAgentID,
		agentState.AgentInstanceID,
		inputs,
	)
	if err != nil {
		var statusError *telemetry.HTTPStatusError
		if errors.As(err, &statusError) && statusError.StatusCode == http.StatusGone {
			return ErrControlPollRequired
		}

		return err
	}
	if len(acknowledged) == 0 {
		return nil
	}

	eventIDs := make([]string, 0, len(acknowledged))
	quarantinedCount := 0
	quarantineStatuses := make(map[int]int)

	for _, source := range acknowledged {
		if source.Kind != "server" {
			return fmt.Errorf("Central acknowledged non-host telemetry source %q", source.Kind)
		}

		eventIDs = append(eventIDs, source.EventID)
		if source.Quarantined {
			quarantinedCount++
			quarantineStatuses[source.QuarantineStatus]++
		}
	}

	if err := a.telemetrySpool.Acknowledge(eventIDs); err != nil {
		return fmt.Errorf("acknowledge completed host telemetry: %w", err)
	}
	if err := a.telemetrySender.Complete(); err != nil {
		return fmt.Errorf("finalize telemetry batch: %w", err)
	}

	for _, source := range acknowledged {
		if source.QuarantineStatus == http.StatusGone {
			return ErrControlPollRequired
		}
	}

	a.logger.Info(
		"Host telemetry delivery disposition persisted; local spool records acknowledged",
		"record_count", len(acknowledged),
		"quarantined_count", quarantinedCount,
		"quarantine_status_counts", quarantineStatuses,
	)

	return nil
}

func serverStreamAllowed(
	decisions map[string]activation.GateDecision,
	stream string,
) bool {
	requiredCapability, found := telemetry.RequiredCapability(stream)
	if !found || !telemetry.IsServerStream(stream) {
		return false
	}

	decision, found := decisions["__host__"]
	return found && decision.Enabled && hasCapability(decision.Capabilities, requiredCapability)
}
