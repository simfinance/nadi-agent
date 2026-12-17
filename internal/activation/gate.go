package activation

import (
    "errors"
    "strings"

    "nadi-agent/internal/control"
    "nadi-agent/internal/state"
)

type GateDecision struct {
    Enabled      bool
    Reason       string
    GrantID      string
    Capabilities []string
}

type Gate struct
{
}

func (g *Gate) Evaluate(
    application state.EnrolledApplication,
    polled *control.Application,
) GateDecision {
    decision := GateDecision{
        Enabled: false,
        Reason:  "monitoring is waiting for Central admin approval",
    }

    if polled == nil {
        decision.Reason = "application is missing from the latest Control Poll response"
        return decision
    }

    if strings.TrimSpace(polled.ApplicationID) == "" || polled.ApplicationID != application.ApplicationID {
        decision.Reason = "Control Poll application identity mismatch"
        return decision
    }

    if polled.RegistrationStatus != "approved" {
        decision.Reason = "application registration is not approved"
        return decision
    }

    if polled.ActivationStatus != "active" || polled.MonitoringStatus != "active" || !polled.MonitoringEnabled {
        decision.Reason = "Central admin approval is not active"
        return decision
    }

    decision.Enabled = true
    decision.Reason = "application is approved and monitoring is active"
    decision.GrantID = "central-approved"
    decision.Capabilities = []string{
        "server_metrics",
        "application_metrics",
        "application_logs",
        "database_monitoring",
        "queue_monitoring",
        "scheduler_monitoring",
        "system_logs",
    }

    return decision
}

func ValidateAgentMonitoringState(agent control.AgentInfo) error {
    if agent.InstallationState != "installed" {
        return errors.New("Agent installation_state is not installed")
    }

    return nil
}
