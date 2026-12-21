package activation

import (
	"testing"

	"nadi-agent/internal/control"
)

func TestValidateAgentMonitoringStateRequiresApprovalAndInstallation(t *testing.T) {
	tests := []struct {
		name              string
		status            string
		installationState string
		wantError         bool
	}{
		{
			name:              "pending registration",
			status:            "pending",
			installationState: "installed",
			wantError:         true,
		},
		{
			name:              "not installed",
			status:            "approved",
			installationState: "registered",
			wantError:         true,
		},
		{
			name:              "approved and installed",
			status:            "approved",
			installationState: "installed",
			wantError:         false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateAgentMonitoringState(control.AgentInfo{
				Status:            test.status,
				InstallationState: test.installationState,
			})
			if (err != nil) != test.wantError {
				t.Fatalf("ValidateAgentMonitoringState() error = %v, wantError %t", err, test.wantError)
			}
		})
	}
}
