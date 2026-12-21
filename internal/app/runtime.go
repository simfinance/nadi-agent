package app

import (
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/control"
	"nadi-agent/internal/state"
)

func (a *App) evaluateRuntimeGates(
	_ state.State,
	pollData control.PollData,
	_ time.Time,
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
