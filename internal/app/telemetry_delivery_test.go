package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/appmonitor"
	"nadi-agent/internal/appspool"
	"nadi-agent/internal/control"
	"nadi-agent/internal/servermetrics"
	"nadi-agent/internal/spool"
	"nadi-agent/internal/state"
	"nadi-agent/internal/telemetry"
)

const (
	telemetryTestApplicationID = "11111111-1111-4111-8111-111111111111"
	telemetryTestInstanceID    = "22222222-2222-4222-8222-222222222222"
)

func TestDeliverTelemetryPurgesPendingBatchWhenActivationGrantChanges(t *testing.T) {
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

	applicationID := telemetryTestApplicationID
	oldGrantContext, stopOldGrant := context.WithCancel(context.Background())
	cancel = stopOldGrant
	_, sendErr := sender.Send(
		oldGrantContext,
		"central-agent-1",
		telemetryTestInstanceID,
		"test-agent-credential",
		[]telemetry.InputRecord{{
			Stream:        "application_metrics",
			ObservedAt:    time.Now().UTC(),
			CollectedAt:   time.Now().UTC(),
			ApplicationID: &applicationID,
			Data:          json.RawMessage(`{"status":"ok"}`),
			Source: telemetry.Source{
				Kind:          "application",
				ApplicationID: applicationID,
				GrantID:       "grant-old",
				EventID:       "event-old-grant",
			},
		}},
	)
	stopOldGrant()
	if sendErr == nil {
		t.Fatal("expected interrupted delivery to retain a pending batch")
	}

	serverSpool, err := spool.Open(filepath.Join(directory, "server-spool"), spool.DefaultMaxBytes, spool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open server spool: %v", err)
	}
	applicationSpool, err := appspool.Open(filepath.Join(directory, "application-spool"), appspool.DefaultMaxBytes, appspool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open application spool: %v", err)
	}
	agent := &App{
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		telemetrySpool:   serverSpool,
		applicationSpool: applicationSpool,
		telemetrySender:  sender,
		controlHTTP: &control.Client{
			Token: "test-agent-credential",
		},
	}
	agentState := state.State{
		CentralAgentID:  "central-agent-1",
		AgentInstanceID: telemetryTestInstanceID,
		Applications: []state.EnrolledApplication{
			{
				ApplicationID: applicationID,
			},
		},
	}
	decisions := map[string]activation.GateDecision{
		applicationID: {
			Enabled: true,
			GrantID: "grant-current",
			Capabilities: []string{
				appmonitor.CapabilityApplicationMetrics,
			},
		},
	}

	if err := agent.deliverTelemetry(context.Background(), agentState, false, decisions); err != nil {
		t.Fatalf("deliver telemetry after grant change: %v", err)
	}

	_, hasPending, err := sender.PendingSources()
	if err != nil {
		t.Fatalf("inspect pending telemetry after grant change: %v", err)
	}
	if hasPending {
		t.Fatal("pending telemetry from the previous Activation Grant was not purged")
	}
	if _, err := os.Stat(filepath.Join(directory, "delivery", "quarantine.ndjson")); !os.IsNotExist(err) {
		t.Fatalf("previous-grant telemetry was retained in quarantine: %v", err)
	}
}

func TestDeliverTelemetryAcknowledgesServerAndApplicationSpoolsAfterCentralACK(t *testing.T) {
	requestCount := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++

		if request.Method != http.MethodPost || request.URL.Path != telemetry.EndpointPath {
			t.Errorf("unexpected telemetry request: %s %s", request.Method, request.URL.Path)
			writer.WriteHeader(http.StatusNotFound)
			return
		}

		var batch telemetry.Batch
		if err := json.NewDecoder(request.Body).Decode(&batch); err != nil {
			t.Errorf("decode telemetry batch: %v", err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if batch.AgentInstanceID != telemetryTestInstanceID || len(batch.Records) == 0 {
			t.Errorf("unexpected telemetry batch identity or empty records: %#v", batch)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}

		switch requestCount {
		case 1:
			expectedStreams := map[string]bool{
				"server_metrics": false,
				"nginx_metrics":  false,
			}
			if len(batch.Records) != len(expectedStreams) {
				t.Errorf("expected server and Nginx telemetry streams: %#v", batch.Records)
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, record := range batch.Records {
				if record.ApplicationID != nil {
					t.Errorf("server telemetry must omit application_id: %#v", record)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				if _, found := expectedStreams[record.Stream]; !found {
					t.Errorf("unexpected server telemetry stream %q", record.Stream)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				expectedStreams[record.Stream] = true
			}
			for stream, found := range expectedStreams {
				if !found {
					t.Errorf("server telemetry stream %q was not delivered", stream)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
			}
		case 2:
			expectedStreams := map[string]bool{
				"application_metrics":  false,
				"database_metrics":     false,
				"database_connections": false,
				"queue_metrics":        false,
				"scheduler_metrics":    false,
			}
			if len(batch.Records) != len(expectedStreams) {
				t.Errorf("expected application, database, queue, and scheduler streams: %#v", batch.Records)
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, record := range batch.Records {
				if record.ApplicationID == nil ||
					*record.ApplicationID != telemetryTestApplicationID {
					t.Errorf("application telemetry has an invalid application scope: %#v", record)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				if _, found := expectedStreams[record.Stream]; !found {
					t.Errorf("unexpected application telemetry stream %q", record.Stream)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				expectedStreams[record.Stream] = true

				switch record.Stream {
				case "database_metrics":
					var databaseMetric map[string]json.RawMessage
					if err := json.Unmarshal(record.Data, &databaseMetric); err != nil {
						t.Errorf("decode database metric record: %v", err)
						break
					}
					if _, found := databaseMetric["connections"]; found {
						t.Error("database_metrics must not include the connections collection")
					}
					if string(databaseMetric["status"]) != `"ok"` {
						t.Errorf("unexpected default database status: %s", databaseMetric["status"])
					}
				case "database_connections":
					var databaseConnections struct {
						Connections map[string]struct {
							Status string `json:"status"`
						} `json:"connections"`
					}
					if err := json.Unmarshal(record.Data, &databaseConnections); err != nil {
						t.Errorf("decode database connections record: %v", err)
						break
					}
					if databaseConnections.Connections["mysql"].Status != "up" ||
						databaseConnections.Connections["reporting"].Status != "down" {
						t.Errorf("database connection states were not preserved: %#v", databaseConnections.Connections)
					}
				}
			}
			for stream, found := range expectedStreams {
				if !found {
					t.Errorf("application telemetry stream %q was not delivered", stream)
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
			}
		default:
			t.Errorf("unexpected additional telemetry request: %d", requestCount)
			writer.WriteHeader(http.StatusBadRequest)
			return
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

	agent, agentState, decisions := newTelemetryDeliveryTestAgent(t, server)

	if err := agent.deliverTelemetry(context.Background(), agentState, true, decisions); err != nil {
		t.Fatalf("deliver server telemetry: %v", err)
	}

	serverRecords, err := agent.telemetrySpool.ReadBatch(10)
	if err != nil {
		t.Fatalf("read server spool after ACK: %v", err)
	}
	applicationRecords, err := agent.applicationSpool.ReadBatch(telemetryTestApplicationID, 10)
	if err != nil {
		t.Fatalf("read application spool after server ACK: %v", err)
	}
	if len(serverRecords) != 0 {
		t.Fatalf("server source record remained after valid ACK: %#v", serverRecords)
	}
	if len(applicationRecords) != 1 {
		t.Fatalf("application source record should remain until its own ACK: %#v", applicationRecords)
	}

	if err := agent.deliverTelemetry(context.Background(), agentState, true, decisions); err != nil {
		t.Fatalf("deliver application telemetry: %v", err)
	}

	applicationRecords, err = agent.applicationSpool.ReadBatch(telemetryTestApplicationID, 10)
	if err != nil {
		t.Fatalf("read application spool after ACK: %v", err)
	}
	if len(applicationRecords) != 0 {
		t.Fatalf("application source record remained after valid ACK: %#v", applicationRecords)
	}
	if requestCount != 2 {
		t.Fatalf("expected one server batch and one application batch, got %d requests", requestCount)
	}

	_, hasPending, err := agent.telemetrySender.PendingSources()
	if err != nil {
		t.Fatalf("inspect sender pending state: %v", err)
	}
	if hasPending {
		t.Fatal("sender pending batch remained after valid ACK and local completion")
	}
}

func TestDeliverTelemetryRetainsLocalSpoolsWhenCentralACKIsInvalid(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var batch telemetry.Batch
		if err := json.NewDecoder(request.Body).Decode(&batch); err != nil {
			t.Errorf("decode telemetry batch: %v", err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}

		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"success": true,
			"data": map[string]any{
				"success":         true,
				"batch_id":        "33333333-3333-4333-8333-333333333333",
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

	agent, agentState, decisions := newTelemetryDeliveryTestAgent(t, server)

	err := agent.deliverTelemetry(context.Background(), agentState, true, decisions)
	if err == nil {
		t.Fatal("expected mismatched Central batch ID to be rejected")
	}

	serverRecords, readErr := agent.telemetrySpool.ReadBatch(10)
	if readErr != nil {
		t.Fatalf("read server spool after invalid ACK: %v", readErr)
	}
	applicationRecords, readErr := agent.applicationSpool.ReadBatch(telemetryTestApplicationID, 10)
	if readErr != nil {
		t.Fatalf("read application spool after invalid ACK: %v", readErr)
	}
	if len(serverRecords) != 1 {
		t.Fatalf("server source record was removed without a valid ACK: %#v", serverRecords)
	}
	if len(applicationRecords) != 1 {
		t.Fatalf("application source record was removed without a valid ACK: %#v", applicationRecords)
	}

	pendingSources, hasPending, pendingErr := agent.telemetrySender.PendingSources()
	if pendingErr != nil {
		t.Fatalf("inspect pending sender batch: %v", pendingErr)
	}
	if !hasPending || len(pendingSources) != 2 {
		t.Fatalf("invalid ACK must leave the pending batch and source intact: %#v", pendingSources)
	}
}

func newTelemetryDeliveryTestAgent(
	t *testing.T,
	server *httptest.Server,
) (*App, state.State, map[string]activation.GateDecision) {
	t.Helper()

	now := time.Now().UTC()
	directory := t.TempDir()

	serverSpool, err := spool.Open(filepath.Join(directory, "server-spool"), spool.DefaultMaxBytes, spool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open server spool: %v", err)
	}
	applicationSpool, err := appspool.Open(filepath.Join(directory, "application-spool"), appspool.DefaultMaxBytes, appspool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open application spool: %v", err)
	}
	sender, err := telemetry.NewSenderWithHTTPClient(
		server.URL,
		filepath.Join(directory, "delivery"),
		server.Client(),
	)
	if err != nil {
		t.Fatalf("create telemetry sender: %v", err)
	}

	if _, err := serverSpool.Append("server-1", "central-agent-1", servermetrics.Snapshot{
		Timestamp: now,
		Hostname:  "test-server",
	}); err != nil {
		t.Fatalf("append server source record: %v", err)
	}
	if _, err := applicationSpool.AppendForGrant("server-1", "central-agent-1", telemetryTestApplicationID, "grant-current", appmonitor.Snapshot{
		Timestamp: now,
		Health: appmonitor.EndpointResult{
			Status: appmonitor.StatusAvailable,
			Data:   json.RawMessage(`{"status":"ok"}`),
		},
		Database: appmonitor.EndpointResult{
			Status: appmonitor.StatusAvailable,
			Data: json.RawMessage(`{
				"status":"ok",
				"driver":"mysql",
				"latency_ms":2.5,
				"checked_at":"2026-12-16T00:00:00Z",
				"cache_hit":false,
				"connections_status":"degraded",
				"connection_count":2,
				"up_count":1,
				"down_count":1,
				"connections":{
					"mysql":{"status":"up","driver":"mysql","latency_ms":2.5},
					"reporting":{"status":"down","driver":"pgsql","error_code":"database_connection_failed"}
				}
			}`),
		},
		Queue: appmonitor.EndpointResult{
			Status: appmonitor.StatusAvailable,
			Data:   json.RawMessage(`{"status":"ok","pending_jobs":2}`),
		},
		Scheduler: appmonitor.EndpointResult{
			Status: appmonitor.StatusAvailable,
			Data:   json.RawMessage(`{"status":"ok","scheduled_events_total":3}`),
		},
	}); err != nil {
		t.Fatalf("append application source record: %v", err)
	}

	agent := &App{
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		telemetrySpool:   serverSpool,
		applicationSpool: applicationSpool,
		telemetrySender:  sender,
		controlHTTP: &control.Client{
			Token: "test-agent-credential",
		},
	}

	agentState := state.State{
		CentralAgentID:  "central-agent-1",
		AgentInstanceID: telemetryTestInstanceID,
		Applications: []state.EnrolledApplication{
			{
				ApplicationID: telemetryTestApplicationID,
			},
		},
	}
	decisions := map[string]activation.GateDecision{
		telemetryTestApplicationID: {
			Enabled: true,
			GrantID: "grant-current",
			Capabilities: []string{
				"server_metrics",
				appmonitor.CapabilityApplicationMetrics,
				appmonitor.CapabilityDatabaseMonitoring,
				appmonitor.CapabilityQueueMonitoring,
				appmonitor.CapabilitySchedulerMonitoring,
			},
		},
	}

	return agent, agentState, decisions
}
