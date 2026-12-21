package enrollment

import (
	"testing"

	"nadi-agent/internal/state"
)

func TestApplyResponsePersistsCoreRegistrationWithoutCredentials(t *testing.T) {
	current := state.State{
		AgentInstanceID:  "instance-123",
		EnrollmentStatus: "unregistered",
	}
	response := Response{
		Success: true,
		Data: ResponseData{
			ServerID:        "server-123",
			AgentID:         "agent-123",
			AgentInstanceID: "instance-123",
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
		t.Fatalf("ApplyResponse returned error: %v", err)
	}
	if updated.PendingEnrollment != nil {
		t.Fatal("pending registration request was not cleared")
	}
	if updated.EnrollmentStatus != "registered" {
		t.Fatalf("unexpected local registration status: %q", updated.EnrollmentStatus)
	}
	if len(updated.Applications) != 0 {
		t.Fatalf("Agent Core registration must not attach Laravel applications: %#v", updated.Applications)
	}
}

func TestApplyResponseRejectsMismatchedAgentIdentity(t *testing.T) {
	response := Response{
		Success: true,
		Data: ResponseData{
			AgentInstanceID: "different-instance",
		},
	}

	_, err := ApplyResponse(state.State{AgentInstanceID: "local-instance"}, response, nil)
	if err == nil {
		t.Fatal("expected mismatched Agent identity to be rejected")
	}
}
