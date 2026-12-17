package activation

import (
    "testing"

    "nadi-agent/internal/control"
    "nadi-agent/internal/state"
)

func TestEvaluateFailsClosedWhenApplicationMissing(t *testing.T) {
    gate := &Gate{}
    application := state.EnrolledApplication{ApplicationID: "app-1"}

    decision := gate.Evaluate(application, nil)

    if decision.Enabled {
        t.Fatal("expected monitoring gate to remain disabled")
    }
    if decision.Reason != "application is missing from the latest Control Poll response" {
        t.Fatalf("unexpected gate reason: %s", decision.Reason)
    }
}

func TestEvaluateRequiresCentralActiveStatuses(t *testing.T) {
    gate := &Gate{}
    application := state.EnrolledApplication{ApplicationID: "app-1"}
    polled := &control.Application{
        ApplicationID:      "app-1",
        RegistrationStatus: "approved",
        ActivationStatus:   "pending",
        MonitoringStatus:   "active",
        MonitoringEnabled:  true,
    }

    decision := gate.Evaluate(application, polled)

    if decision.Enabled {
        t.Fatal("expected monitoring gate to remain disabled while activation is pending")
    }
    if decision.Reason != "Central admin approval is not active" {
        t.Fatalf("unexpected gate reason: %s", decision.Reason)
    }
}

func TestValidateAgentMonitoringStateRequiresInstalled(t *testing.T) {
    err := ValidateAgentMonitoringState(control.AgentInfo{InstallationState: "registered"})
    if err == nil {
        t.Fatal("expected non-installed Agent to be rejected")
    }

    if err := ValidateAgentMonitoringState(control.AgentInfo{InstallationState: "installed"}); err != nil {
        t.Fatalf("expected installed Agent to pass: %v", err)
    }
}

func TestAdminApprovalOpensMonitoringWithoutGrantOrSignature(t *testing.T) {
    gate := &Gate{}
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

    decision := gate.Evaluate(application, pending)
    if decision.Enabled {
        t.Fatal("monitoring must remain disabled before admin approval")
    }

    approved := &control.Application{
        ApplicationID:      "application-1",
        RegistrationStatus: "approved",
        ActivationStatus:   "active",
        MonitoringStatus:   "active",
        MonitoringEnabled:  true,
    }

    decision = gate.Evaluate(application, approved)
    if !decision.Enabled {
        t.Fatalf("monitoring should start after admin approval: %s", decision.Reason)
    }
    if decision.GrantID != "central-approved" {
        t.Fatalf("unexpected approval marker: %q", decision.GrantID)
    }
    if len(decision.Capabilities) < 6 {
        t.Fatalf("expected complete monitoring capability set, got %#v", decision.Capabilities)
    }
}
