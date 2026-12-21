package activation

import (
	"errors"

	"nadi-agent/internal/control"
)

type GateDecision struct {
	Enabled      bool
	Reason       string
	ApprovalID   string
	Capabilities []string
}

func ValidateAgentMonitoringState(agent control.AgentInfo) error {
	if agent.Status != "approved" {
		return errors.New("Agent registration is not approved")
	}

	if agent.InstallationState != "installed" {
		return errors.New("Agent installation_state is not installed")
	}

	return nil
}
