package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/servermetrics"
	"nadi-agent/internal/spool"
	"nadi-agent/internal/state"
	"nadi-agent/internal/telemetry"
)

const telemetryTestInstanceID = "22222222-2222-4222-8222-222222222222"

func TestDeliverTelemetryPurgesPendingApplicationScope(t *testing.T) {
	var cancel context.CancelFunc
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if cancel != nil {
			cancel()
		}
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	directory := t.TempDir()
	sender, err := telemetry.NewSenderWithHTTPClient(
		server.URL,
		filepath.Join(directory, "delivery"),
		server.Client(),
	)
	if err != nil {
		t.Fatalf("create telemetry sender: %v", err)
	}

	applicationID := "11111111-1111-4111-8111-111111111111"
	ctx, stop := context.WithCancel(context.Background())
	cancel = stop
	_, sendErr := sender.Send(ctx, "central-agent-1", telemetryTestInstanceID, []telemetry.InputRecord{{
		Stream:        "application_metrics",
		ObservedAt:    time.Now().UTC(),
		CollectedAt:   time.Now().UTC(),
		ApplicationID: &applicationID,
		Data:          json.RawMessage(`{"status":"ok"}`),
		Source: telemetry.Source{
			Kind:          "application",
			ApplicationID: applicationID,
			ApprovalID:    "approval-old",
			EventID:       "event-old-approval",
		},
	}})
	stop()
	if sendErr == nil {
		t.Fatal("expected interrupted application delivery to retain a pending batch")
	}

	serverSpool, err := spool.Open(filepath.Join(directory, "server-spool"), spool.DefaultMaxBytes, spool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open host spool: %v", err)
	}

	agent := &App{
		logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		telemetrySpool:  serverSpool,
		telemetrySender: sender,
	}
	decisions := map[string]activation.GateDecision{
		"__host__": {
			Enabled:      false,
			Capabilities: []string{},
		},
	}

	if err := agent.deliverTelemetry(context.Background(), state.State{
		CentralAgentID:  "central-agent-1",
		AgentInstanceID: telemetryTestInstanceID,
	}, false, decisions); err != nil {
		t.Fatalf("reject pending application scope: %v", err)
	}

	_, hasPending, err := sender.PendingSources()
	if err != nil {
		t.Fatalf("inspect pending telemetry: %v", err)
	}
	if hasPending {
		t.Fatal("Agent Core must not retain or deliver Laravel application telemetry")
	}
}

func TestDeliverTelemetryAcknowledgesHostSpoolAfterCentralACK(t *testing.T) {
	requestCount := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++

		var batch telemetry.Batch
		if err := json.NewDecoder(request.Body).Decode(&batch); err != nil {
			t.Errorf("decode telemetry batch: %v", err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(batch.Records) != 2 {
			t.Errorf("expected server_metrics and nginx_metrics, got %#v", batch.Records)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, record := range batch.Records {
			if record.ApplicationID != nil {
				t.Errorf("host telemetry unexpectedly contains application_id: %#v", record)
			}
			if record.Stream != "server_metrics" && record.Stream != "nginx_metrics" {
				t.Errorf("unexpected Agent Core stream %q", record.Stream)
			}
		}

		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"success": true,
			"data": map[string]any{
				"success":         true,
				"batch_id":        batch.BatchID,
				"status":          "accepted",
				"record_count":    len(batch.Records),
				"accepted_count":  len(batch.Records),
				"duplicate_count": 0,
				"rejected_count":  0,
				"replayed":        false,
			},
		})
	}))
	defer server.Close()

	directory := t.TempDir()
	serverSpool, err := spool.Open(filepath.Join(directory, "host-spool"), spool.DefaultMaxBytes, spool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open host spool: %v", err)
	}
	now := time.Now().UTC()
	if _, err := serverSpool.Append("server-1", "central-agent-1", servermetrics.Snapshot{
		Timestamp: now,
		Hostname:  "test-server",
	}); err != nil {
		t.Fatalf("append host metrics: %v", err)
	}

	sender, err := telemetry.NewSenderWithHTTPClient(
		server.URL,
		filepath.Join(directory, "delivery"),
		server.Client(),
	)
	if err != nil {
		t.Fatalf("create telemetry sender: %v", err)
	}

	agent := &App{
		logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		telemetrySpool:  serverSpool,
		telemetrySender: sender,
	}
	agentState := state.State{
		CentralAgentID:  "central-agent-1",
		AgentInstanceID: telemetryTestInstanceID,
	}
	decisions := map[string]activation.GateDecision{
		"__host__": {
			Enabled:      true,
			Capabilities: []string{"server_metrics"},
		},
	}

	if err := agent.deliverTelemetry(context.Background(), agentState, true, decisions); err != nil {
		t.Fatalf("deliver host telemetry: %v", err)
	}

	records, err := serverSpool.ReadBatch(10)
	if err != nil {
		t.Fatalf("read host spool after ACK: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("host records remained after valid Central ACK: %#v", records)
	}
	if requestCount != 1 {
		t.Fatalf("expected one host telemetry request, got %d", requestCount)
	}

	_, hasPending, err := sender.PendingSources()
	if err != nil {
		t.Fatalf("inspect pending sender state: %v", err)
	}
	if hasPending {
		t.Fatal("sender pending batch remained after valid ACK")
	}
}
