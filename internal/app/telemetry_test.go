package app

import (
	"testing"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/config"
)

func TestServerStreamAllowedRequiresExactHostCapability(t *testing.T) {
	tests := []struct {
		name         string
		stream       string
		decisions    map[string]activation.GateDecision
		expected     bool
	}{
		{
			name:     "server metrics capability",
			stream:   "server_metrics",
			decisions: map[string]activation.GateDecision{
				"__host__": {Enabled: true, Capabilities: []string{"server_metrics"}},
			},
			expected: true,
		},
		{
			name:     "server metrics cannot authorize system logs",
			stream:   "nginx_error_logs",
			decisions: map[string]activation.GateDecision{
				"__host__": {Enabled: true, Capabilities: []string{"server_metrics"}},
			},
			expected: false,
		},
		{
			name:     "system logs exact capability",
			stream:   "nginx_error_logs",
			decisions: map[string]activation.GateDecision{
				"__host__": {Enabled: true, Capabilities: []string{"system_logs"}},
			},
			expected: true,
		},
		{
			name:     "closed host gate does not authorize logs",
			stream:   "nginx_error_logs",
			decisions: map[string]activation.GateDecision{
				"__host__": {Enabled: false, Capabilities: []string{"system_logs"}},
			},
			expected: false,
		},
		{
			name:     "application scope cannot authorize host telemetry",
			stream:   "server_metrics",
			decisions: map[string]activation.GateDecision{
				"application-1": {Enabled: true, Capabilities: []string{"server_metrics"}},
			},
			expected: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if actual := serverStreamAllowed(test.decisions, test.stream); actual != test.expected {
				t.Fatalf("serverStreamAllowed() = %t, want %t", actual, test.expected)
			}
		})
	}
}

func TestLogTelemetryRequiresBothCentralAndAgentSettings(t *testing.T) {
	tests := []struct {
		name           string
		agentEnabled   bool
		centralEnabled bool
		expected       bool
	}{
		{
			name:           "Central gate disabled",
			agentEnabled:   true,
			centralEnabled: false,
			expected:       false,
		},
		{
			name:           "Agent local setting disabled",
			agentEnabled:   false,
			centralEnabled: true,
			expected:       false,
		},
		{
			name:           "both gates enabled",
			agentEnabled:   true,
			centralEnabled: true,
			expected:       true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := &App{
				config: config.Config{
					LogTelemetryEnabled: test.agentEnabled,
				},
				centralLogsEnabled: test.centralEnabled,
			}

			if actual := agent.logTelemetryAllowed(); actual != test.expected {
				t.Fatalf("logTelemetryAllowed() = %t, want %t", actual, test.expected)
			}
		})
	}
}
