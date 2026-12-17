package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/appmonitor"
	"nadi-agent/internal/appspool"
	"nadi-agent/internal/state"
)

func TestCollectApplicationMetricsClearsSpoolWhenActivationGateCloses(t *testing.T) {
	store, err := appspool.Open(t.TempDir(), appspool.DefaultMaxBytes, appspool.DefaultMaxRecords)
	if err != nil {
		t.Fatalf("open application spool: %v", err)
	}

	_, err = store.AppendForApproval(
		"server-1",
		"agent-1",
		"app-1",
		"approval-previous",
		appmonitor.Snapshot{Timestamp: time.Now().UTC()},
	)
	if err != nil {
		t.Fatalf("append previous-approval telemetry: %v", err)
	}

	agent := &App{
		logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		applicationSpool: store,
	}
	agentState := state.State{
		Applications: []state.EnrolledApplication{
			{
				ApplicationID: "app-1",
			},
		},
	}

	agent.collectApplicationMetrics(
		context.Background(),
		agentState,
		map[string]activation.GateDecision{},
	)

	records, err := store.ReadBatch("app-1", 10)
	if err != nil {
		t.Fatalf("read application spool after gate closure: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("application telemetry remained after approval gate closure: %#v", records)
	}
}
