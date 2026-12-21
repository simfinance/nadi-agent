package app

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"nadi-agent/internal/control"
	"nadi-agent/internal/state"
)

func TestEvaluateRuntimeGatesAllowsApprovedCoreWithoutApplications(t *testing.T) {
	application := &App{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	allowed, decisions := application.evaluateRuntimeGates(
		state.State{},
		control.PollData{
			Agent: control.AgentInfo{
				ID:                "central-agent-1",
				AgentInstanceID:   "7e2d7f3e-66a1-4b4c-8f55-7e9c2f3c0b11",
				Status:            "approved",
				InstallationState: "installed",
			},
		},
		time.Now().UTC(),
	)

	if !allowed {
		t.Fatal("approved and installed Agent Core must be allowed to collect host telemetry")
	}

	hostDecision, exists := decisions["__host__"]
	if !exists || !hostDecision.Enabled {
		t.Fatal("host telemetry decision must be enabled")
	}

	if len(decisions) != 1 {
		t.Fatalf("expected only one host-scope decision, got %d", len(decisions))
	}

	if !hasCapability(hostDecision.Capabilities, "server_metrics") {
		t.Fatal("host decision must include server_metrics capability")
	}
}

func TestEvaluateRuntimeGatesKeepsPendingCoreDormant(t *testing.T) {
	application := &App{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	allowed, decisions := application.evaluateRuntimeGates(
		state.State{},
		control.PollData{
			Agent: control.AgentInfo{
				ID:                "central-agent-1",
				AgentInstanceID:   "7e2d7f3e-66a1-4b4c-8f55-7e9c2f3c0b11",
				Status:            "pending",
				InstallationState: "installed",
			},
		},
		time.Now().UTC(),
	)

	if allowed {
		t.Fatal("pending Agent Core must not collect host telemetry")
	}

	if len(decisions) != 0 {
		t.Fatalf("pending Agent Core must not receive telemetry capabilities: %#v", decisions)
	}
}
