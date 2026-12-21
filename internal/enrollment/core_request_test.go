package enrollment

import (
	"encoding/json"
	"testing"

	"nadi-agent/internal/state"
)

func TestBuildCoreRequestRegistersOnlyAgentCore(t *testing.T) {
	agentState := state.State{
		AgentInstanceID: "7e2d7f3e-66a1-4b4c-8f55-7e9c2f3c0b11",
		Hostname:        "nadi-host",
	}

	body, requestID, err := BuildCoreRequest(agentState)
	if err != nil {
		t.Fatalf("BuildCoreRequest() error = %v", err)
	}

	var request EnrollmentRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatalf("decode registration request: %v", err)
	}

	if request.RequestID != requestID {
		t.Fatalf("request ID mismatch: body=%q returned=%q", request.RequestID, requestID)
	}

	if !request.Agent.CoreInstalled {
		t.Fatal("Agent Core registration must set core_installed=true")
	}

	if request.Agent.AgentInstanceID != agentState.AgentInstanceID {
		t.Fatalf("agent_instance_id = %q, want %q", request.Agent.AgentInstanceID, agentState.AgentInstanceID)
	}

	if request.Applications == nil || len(request.Applications) != 0 {
		t.Fatalf("Agent Core registration must not include Laravel applications: %#v", request.Applications)
	}
}

func TestApplyResponseAcceptsPendingCoreRegistrationWithoutApplications(t *testing.T) {
	current := state.State{
		AgentInstanceID: "7e2d7f3e-66a1-4b4c-8f55-7e9c2f3c0b11",
		Hostname:        "nadi-host",
	}

	response := Response{
		Success: true,
		Data: ResponseData{
			ServerID:        "server-1",
			AgentID:         "agent-1",
			AgentInstanceID: current.AgentInstanceID,
			AgentStatus:     "pending",
			Control: ControlInfo{
				PollURL:             "https://central.example.test/api/v1/nadi/agent/control/poll",
				PollIntervalSeconds: 30,
			},
			Applications: []ApplicationResponse{},
		},
	}

	updated, err := ApplyResponse(current, response, nil)
	if err != nil {
		t.Fatalf("ApplyResponse() error = %v", err)
	}

	if updated.EnrollmentStatus != "registered" {
		t.Fatalf("local enrollment status = %q, want registered", updated.EnrollmentStatus)
	}

	if updated.CentralAgentID != "agent-1" || updated.CentralServerID != "server-1" {
		t.Fatalf("Central identities were not persisted: agent=%q server=%q", updated.CentralAgentID, updated.CentralServerID)
	}

	if len(updated.Applications) != 0 {
		t.Fatalf("Core registration unexpectedly attached applications: %#v", updated.Applications)
	}
}
