package activation

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"nadi-agent/internal/control"
	"nadi-agent/internal/state"
)

type GateDecision struct {
	Enabled      bool
	Reason       string
	GrantID      string
	Capabilities []string
}

func (v *Verifier) Evaluate(
	application state.EnrolledApplication,
	polled *control.Application,
	agentState state.State,
	now time.Time,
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
	decision.GrantID = "admin-approved"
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

func findStoredGrant(agentState state.State, applicationID string, grantID string) (state.StoredActivationGrant, bool) {
	for index := len(agentState.ActivationGrants) - 1; index >= 0; index-- {
		grant := agentState.ActivationGrants[index]
		if grant.ApplicationID == applicationID && grant.GrantID == grantID {
			return grant, true
		}
	}

	return state.StoredActivationGrant{}, false
}

func ValidateAgentMonitoringState(agent control.AgentInfo) error {
	if agent.InstallationState != "installed" {
		return errors.New("Agent installation_state is not installed")
	}

	return nil
}

func sameCanonicalPayload(stored []byte, latest []byte) (bool, error) {
	storedCanonical, err := CanonicalJSON(stored)
	if err != nil {
		return false, fmt.Errorf("canonicalize stored payload: %w", err)
	}

	latestCanonical, err := CanonicalJSON(latest)
	if err != nil {
		return false, fmt.Errorf("canonicalize latest payload: %w", err)
	}

	return bytes.Equal(storedCanonical, latestCanonical), nil
}
