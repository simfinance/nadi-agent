package appmonitor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCollectUsesOnlyGrantedCapabilities(t *testing.T) {
	calls := make([]string, 0)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls = append(calls, request.URL.Path)
		if request.Header.Get("Authorization") != "Bearer app-secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/_nadi/v1/health":
			writer.Write([]byte(`{"success":true,"data":{"status":"ok","timestamp":"2026-11-21T00:00:00Z"}}`))
		case "/_nadi/v1/info":
			writer.Write([]byte(`{"success":true,"data":{"application_name":"Portal","environment":"production","laravel_version":"12.0","php_version":"8.4"}}`))
		case "/_nadi/v1/database":
			writer.WriteHeader(http.StatusServiceUnavailable)
			writer.Write([]byte(`{"success":false,"data":{"status":"failed","error_code":"database_connection_failed","latency_ms":12.4,"checked_at":"2026-11-21T00:00:00Z"}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	collector := &Collector{client: server.Client()}
	now := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	snapshot := collector.Collect(
		context.Background(),
		server.URL+"/_nadi/v1",
		"app-secret",
		[]string{CapabilityDatabaseMonitoring},
		now,
	)

	if snapshot.Database.Status != StatusDegraded {
		t.Fatalf("expected degraded database status, got %q", snapshot.Database.Status)
	}
	if snapshot.Health.Status != StatusNotEnabled || snapshot.Info.Status != StatusNotEnabled {
		t.Fatal("application metrics endpoints were called without application_metrics capability")
	}
	if len(calls) != 1 || calls[0] != "/_nadi/v1/database" {
		t.Fatalf("unexpected endpoint calls: %#v", calls)
	}
}

func TestCollectApplicationMetricsQueueAndScheduler(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer app-secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/_nadi/v1/health":
			writer.Write([]byte(`{"success":true,"data":{"status":"ok"}}`))
		case "/_nadi/v1/info":
			writer.Write([]byte(`{"success":true,"data":{"application_name":"Portal","environment":"production","laravel_version":"12.0","php_version":"8.4"}}`))
		case "/_nadi/v1/metrics":
			writer.Write([]byte(`{"success":true,"data":{"status":"ok","runtime":{"memory_usage_bytes":1024}}}`))
		case "/_nadi/v1/queue":
			writer.Write([]byte(`{"success":true,"data":{"status":"ok","pending_jobs":3,"jobs_processed_total":10}}`))
		case "/_nadi/v1/scheduler":
			writer.Write([]byte(`{"success":true,"data":{"status":"ok","scheduled_events_total":4,"due_events":1}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	collector := &Collector{client: server.Client()}
	snapshot := collector.Collect(
		context.Background(),
		server.URL,
		"app-secret",
		[]string{CapabilityApplicationMetrics, CapabilityQueueMonitoring, CapabilitySchedulerMonitoring},
		time.Now().UTC(),
	)
	if snapshot.Health.Status != StatusAvailable || snapshot.Info.Status != StatusAvailable {
		t.Fatalf("expected health and info to be available: %#v %#v", snapshot.Health, snapshot.Info)
	}
	if snapshot.Metrics.Status != StatusAvailable {
		t.Fatalf("expected application metrics to be available, got %#v", snapshot.Metrics)
	}
	if snapshot.Queue.Status != StatusAvailable || snapshot.Scheduler.Status != StatusAvailable {
		t.Fatalf("expected queue and scheduler metrics to be available: %#v %#v", snapshot.Queue, snapshot.Scheduler)
	}

	var info ApplicationInfo
	if err := json.Unmarshal(snapshot.Info.Data, &info); err != nil {
		t.Fatalf("decode application info: %v", err)
	}
	if info.LaravelVersion != "12.0" || info.PHPVersion != "8.4" {
		t.Fatalf("unexpected application info: %#v", info)
	}
}

func TestEndpointURLDoesNotDuplicateBridgePrefix(t *testing.T) {
	got, err := endpointURL("https://app.example.test/_nadi/v1", "health")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://app.example.test/_nadi/v1/health" {
		t.Fatalf("unexpected endpoint URL: %s", got)
	}
}

func TestValidateBaseURLRejectsNonHTTPSAndUserInfo(t *testing.T) {
	for _, value := range []string{
		"http://app.example.test",
		"https://user:pass@app.example.test",
		"https://app.example.test/#fragment",
	} {
		if _, err := validateBaseURL(value); err == nil {
			t.Fatalf("expected URL to be rejected: %s", value)
		}
	}
}

func TestCollectDoesNotFollowRedirects(t *testing.T) {
	redirected := false
	destination := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		redirected = true
		writer.Write([]byte(`{"success":true,"data":{}}`))
	}))
	defer destination.Close()

	source := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, destination.URL+"/_nadi/v1/health", http.StatusFound)
	}))
	defer source.Close()

	client := source.Client()
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	collector := &Collector{client: client}
	snapshot := collector.Collect(
		context.Background(),
		source.URL,
		"app-secret",
		[]string{CapabilityApplicationMetrics},
		time.Now().UTC(),
	)
	if snapshot.Health.Status != StatusUnavailable || snapshot.Health.HTTPStatus != http.StatusFound {
		t.Fatalf("expected redirect to be rejected: %#v", snapshot.Health)
	}
	if redirected {
		t.Fatal("collector followed an application endpoint redirect")
	}
}

func TestCollectApplicationLogsUsesExistingBridgeSummaryEndpoint(t *testing.T) {
	requestCount := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++
		if request.URL.Path != "/_nadi/v1/logs/application" {
			t.Fatalf("unexpected Bridge path %q", request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Bearer app-credential" {
			t.Fatal("application credential was not used for Bridge request")
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
			"success":true,
			"data":{
				"status":"ok",
				"source":"laravel_application",
				"entries":[{
					"timestamp":"2026-11-23T08:00:00Z",
					"level":"ERROR",
					"exception_type":"RuntimeException",
					"fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				}],
				"count":1,
				"truncated":false,
				"checked_at":"2026-11-23T08:00:00Z"
			}
		}`))
	}))
	defer server.Close()

	collector := NewCollector(time.Second)
	collector.client = server.Client()
	snapshot := collector.Collect(
		context.Background(),
		server.URL+"/_nadi/v1",
		"app-credential",
		[]string{CapabilityApplicationLogs},
		time.Now(),
	)

	if requestCount != 1 {
		t.Fatalf("expected one Bridge application log request, got %d", requestCount)
	}
	if snapshot.Logs.Status != StatusAvailable {
		t.Fatalf("expected application logs available, got %s (%s)", snapshot.Logs.Status, snapshot.Logs.ErrorCode)
	}
	if len(snapshot.Logs.Data) == 0 {
		t.Fatal("expected Bridge application log summary payload")
	}
}

func TestCollectMarksApplicationLogsUnsupportedOnBridge501(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNotImplemented)
		_, _ = writer.Write([]byte(`{"success":false,"error":{"code":"endpoint_not_implemented","message":"unsupported"}}`))
	}))
	defer server.Close()

	collector := NewCollector(time.Second)
	collector.client = server.Client()
	snapshot := collector.Collect(
		context.Background(),
		server.URL+"/_nadi/v1",
		"app-credential",
		[]string{CapabilityApplicationLogs},
		time.Now(),
	)

	if snapshot.Logs.Status != StatusUnsupported {
		t.Fatalf("expected unsupported application logs status, got %s", snapshot.Logs.Status)
	}
}

func TestEndpointURLAllowsOnlyTheKnownNestedApplicationLogsRoute(t *testing.T) {
	baseURL := "https://example.test/_nadi/v1"
	if _, err := endpointURL(baseURL, "logs/application"); err != nil {
		t.Fatalf("known application log route should be accepted: %v", err)
	}
	if _, err := endpointURL(baseURL, "logs/unknown"); err == nil {
		t.Fatal("unknown nested Bridge routes must be rejected")
	}
}

func TestCollectPreservesUnknownQueueAndSchedulerStatesInSuccessfulEnvelopes(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")

		switch request.URL.Path {
		case "/_nadi/v1/queue":
			_, _ = writer.Write([]byte(`{"success":true,"data":{"status":"unknown","workers":{"running":0,"heartbeat":{"status":"missing"}}}}`))
		case "/_nadi/v1/scheduler":
			_, _ = writer.Write([]byte(`{"success":true,"data":{"status":"unknown","heartbeat":{"status":"missing"},"last_run":{"status":"unknown"}}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	collector := &Collector{client: server.Client()}
	snapshot := collector.Collect(
		context.Background(),
		server.URL,
		"app-secret",
		[]string{CapabilityQueueMonitoring, CapabilitySchedulerMonitoring},
		time.Now().UTC(),
	)

	if snapshot.Queue.Status != StatusAvailable || snapshot.Scheduler.Status != StatusAvailable {
		t.Fatalf("successful Bridge envelopes must remain available to telemetry mapping: %#v %#v", snapshot.Queue, snapshot.Scheduler)
	}

	var queueData map[string]any
	if err := json.Unmarshal(snapshot.Queue.Data, &queueData); err != nil {
		t.Fatalf("decode queue payload: %v", err)
	}
	if queueData["status"] != "unknown" {
		t.Fatalf("queue payload status was not preserved: %#v", queueData)
	}

	var schedulerData map[string]any
	if err := json.Unmarshal(snapshot.Scheduler.Data, &schedulerData); err != nil {
		t.Fatalf("decode scheduler payload: %v", err)
	}
	if schedulerData["status"] != "unknown" {
		t.Fatalf("scheduler payload status was not preserved: %#v", schedulerData)
	}
}
