package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"nadi-agent/internal/config"
	"nadi-agent/internal/identity"
	"nadi-agent/internal/state"
)

func TestEnrollPersistsCoreRegistrationWithoutApplications(t *testing.T) {
	stateDirectory := t.TempDir()
	instanceID := initializeTestIdentity(t, stateDirectory)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "" {
			t.Errorf("registration request unexpectedly included Authorization")
		}

		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Errorf("read registration request: %v", err)
		}

		if !strings.Contains(string(body), `"core_installed":true`) ||
			!strings.Contains(string(body), `"applications":[]`) {
			t.Errorf("Agent Core registration must identify Core and contain no applications: %s", body)
		}

		fmt.Fprintf(writer, `{"success":true,"message":"Registration pending approval","data":{"server_id":"server-1","agent_id":"agent-1","agent_instance_id":"%s","agent_status":"pending","control":{"poll_url":"https://central.example.test/api/v1/nadi/agent/control/poll","poll_interval_seconds":30},"applications":[]}}`, instanceID)
	}))
	defer server.Close()

	application := New(config.Config{
		CentralURL:  server.URL,
		HTTPTimeout: 2 * time.Second,
		StateDir:    stateDirectory,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := application.Enroll(context.Background(), ""); err != nil {
		t.Fatalf("Enroll returned error: %v", err)
	}

	store, err := state.Open(stateDirectory)
	if err != nil {
		t.Fatalf("open state after registration: %v", err)
	}
	defer store.Close()

	current, err := store.Load()
	if err != nil {
		t.Fatalf("load state after registration: %v", err)
	}
	if current.CentralAgentID != "agent-1" {
		t.Fatalf("unexpected Central Agent ID: %#v", current)
	}
	if len(current.Applications) != 0 {
		t.Fatalf("Agent Core registration unexpectedly attached applications: %#v", current.Applications)
	}
	if current.PendingEnrollment != nil {
		t.Fatal("pending registration request was not cleared after success")
	}
}

func TestEnrollRetryReusesExactPersistedRequest(t *testing.T) {
	stateDirectory := t.TempDir()
	instanceID := initializeTestIdentity(t, stateDirectory)

	var mutex sync.Mutex
	var firstBody string
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}

		mutex.Lock()
		defer mutex.Unlock()
		requestCount++
		if requestCount == 1 {
			firstBody = string(body)
			http.Error(writer, `{"success":false,"message":"temporary failure"}`, http.StatusServiceUnavailable)
			return
		}
		if string(body) != firstBody {
			t.Errorf("retry did not reuse the exact registration request body")
		}

		fmt.Fprintf(writer, `{"success":true,"message":"ok","data":{"server_id":"server-1","agent_id":"agent-1","agent_instance_id":"%s","agent_status":"pending","control":{"poll_url":"https://central.example.test/api/v1/nadi/agent/control/poll","poll_interval_seconds":30},"applications":[]}}`, instanceID)
	}))
	defer server.Close()

	cfg := config.Config{
		CentralURL:  server.URL,
		HTTPTimeout: 2 * time.Second,
		StateDir:    stateDirectory,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	firstAttempt := New(cfg, logger)
	if err := firstAttempt.Enroll(context.Background(), ""); err == nil {
		t.Fatal("expected first registration attempt to fail")
	}

	store, err := state.Open(stateDirectory)
	if err != nil {
		t.Fatalf("open state after first attempt: %v", err)
	}
	pending, err := store.Load()
	if err != nil {
		t.Fatalf("load pending state: %v", err)
	}
	if pending.PendingEnrollment == nil {
		t.Fatal("pending registration request was not persisted after network failure")
	}
	persistedBody := pending.PendingEnrollment.Body
	store.Close()

	secondAttempt := New(cfg, logger)
	if err := secondAttempt.Enroll(context.Background(), ""); err != nil {
		t.Fatalf("retry registration: %v", err)
	}

	if !strings.Contains(persistedBody, `"request_id"`) {
		t.Fatal("persisted registration request is missing request_id")
	}
	if requestCount != 2 {
		t.Fatalf("expected two registration requests, got %d", requestCount)
	}
}

func initializeTestIdentity(t *testing.T, directory string) string {
	t.Helper()

	store, err := state.Open(directory)
	if err != nil {
		t.Fatalf("open state for test identity: %v", err)
	}
	defer store.Close()

	current, err := identity.Ensure(store)
	if err != nil {
		t.Fatalf("initialize test identity: %v", err)
	}

	return current.AgentInstanceID
}

func TestEnrollAlreadyRegisteredDoesNotSendDuplicateRequest(t *testing.T) {
	stateDirectory := t.TempDir()
	store, err := state.Open(stateDirectory)
	if err != nil {
		t.Fatalf("open state: %v", err)
	}

	current, err := identity.Ensure(store)
	if err != nil {
		t.Fatalf("initialize identity: %v", err)
	}
	current.CentralAgentID = "central-agent-1"
	current.CentralServerID = "central-server-1"
	current.ControlPollURL = "https://central.example.test/api/v1/nadi/agent/control/poll"
	current.EnrollmentStatus = "registered"
	if err := store.Save(current); err != nil {
		t.Fatalf("save registered identity: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close state: %v", err)
	}

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	application := New(config.Config{
		CentralURL:  server.URL,
		HTTPTimeout: 2 * time.Second,
		StateDir:    stateDirectory,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := application.Enroll(context.Background(), ""); err != nil {
		t.Fatalf("repeat registration should be idempotent: %v", err)
	}
	if requestCount != 0 {
		t.Fatalf("registered Agent Core sent %d duplicate registration requests", requestCount)
	}
}
