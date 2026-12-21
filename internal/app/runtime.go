package app

import (
	"fmt"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/control"
	"nadi-agent/internal/state"
)

func syncApplicationControlState(current *state.State, pollData control.PollData) {
	applicationsByID := make(map[string]control.Application, len(pollData.Applications))
	for _, application := range pollData.Applications {
		applicationsByID[application.ApplicationID] = application
	}

	for index := range current.Applications {
		polled, found := applicationsByID[current.Applications[index].ApplicationID]
		if !found {
			current.Applications[index].RegistrationStatus = "unknown"
			current.Applications[index].ActivationStatus = "unknown"
			current.Applications[index].MonitoringStatus = "unknown"
			continue
		}

		current.Applications[index].RegistrationStatus = polled.RegistrationStatus
		current.Applications[index].ActivationStatus = polled.ActivationStatus
		current.Applications[index].MonitoringStatus = polled.MonitoringStatus
	}
}

func (a *App) evaluateRuntimeGates(
	current state.State,
	pollData control.PollData,
	now time.Time,
) (bool, map[string]activation.GateDecision) {
	if err := activation.ValidateAgentMonitoringState(pollData.Agent); err != nil {
		a.logger.Warn("Agent Core host telemetry gate is closed", "reason", err)
		return false, map[string]activation.GateDecision{}
	}

	decision := activation.GateDecision{
		Enabled:    true,
		Reason:     "Agent Core is approved and installed",
		ApprovalID: "central-approved",
		Capabilities: []string{
			"server_metrics",
			"system_logs",
		},
	}

	a.logger.Info(
		"Agent Core host telemetry gate is open",
		"agent_instance_id", pollData.Agent.AgentInstanceID,
		"capabilities", decision.Capabilities,
	)

	return true, map[string]activation.GateDecision{
		"__host__": decision,
	}
}

func (a *App) logTelemetryAllowed() bool {
	return a.config.LogTelemetryEnabled && a.centralLogsEnabled
}

func hasCapability(capabilities []string, required string) bool {
	for _, capability := range capabilities {
		if capability == required {
			return true
		}
	}

	return false
}

func persistApplicationControlState(store *state.Store, current *state.State, pollData control.PollData) error {
	syncApplicationControlState(current, pollData)
	if err := store.Save(*current); err != nil {
		return fmt.Errorf("persist latest Central application control state: %w", err)
	}

	return nil
}
