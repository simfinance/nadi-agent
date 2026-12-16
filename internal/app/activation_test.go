package app

import (
	"testing"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/control"
	"nadi-agent/internal/state"
)

func TestAdminApprovalOpensMonitoringWithoutActivationGrant(t *testing.T) {
	verifier := &activation.Verifier{}
	application := state.EnrolledApplication{
		ApplicationID: "application-1",
	}

	pending := &control.Application{
		ApplicationID:      "application-1",
		RegistrationStatus: "pending",
		ActivationStatus:   "pending",
		MonitoringStatus:   "dormant",
		MonitoringEnabled:  false,
	}

	decision := verifier.Evaluate(application, pending, state.State{}, time.Now().UTC())
	if decision.Enabled {
		t.Fatal("monitoring must remain disabled before admin approval")
	}

	approved := &control.Application{
		ApplicationID:      "application-1",
		RegistrationStatus: "approved",
		ActivationStatus:   "active",
		MonitoringStatus:   "active",
		MonitoringEnabled:  true,
		ActivationGrant:    nil,
	}

	decision = verifier.Evaluate(application, approved, state.State{}, time.Now().UTC())
	if !decision.Enabled {
		t.Fatalf("monitoring should start after admin approval without an activation grant: %s", decision.Reason)
	}
	if decision.GrantID != "admin-approved" {
		t.Fatalf("unexpected approval state marker: %q", decision.GrantID)
	}
	if len(decision.Capabilities) < 6 {
		t.Fatalf("expected complete monitoring capability set, got %#v", decision.Capabilities)
	}
}
