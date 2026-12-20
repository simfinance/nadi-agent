package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"nadi-agent/internal/activation"
	"nadi-agent/internal/appmonitor"
	"nadi-agent/internal/appspool"
	"nadi-agent/internal/logtelemetry"
	"nadi-agent/internal/state"
	"nadi-agent/internal/telemetry"
)

var ErrControlPollRequired = errors.New("Central returned HTTP 410; refresh Control Poll immediately")

func (a *App) deliverTelemetry(
	ctx context.Context,
	agentState state.State,
	serverMetricsAllowed bool,
	decisions map[string]activation.GateDecision,
) error {
	logsEnabled := a.config.LogTelemetryEnabled && a.centralLogsEnabled

	pendingSources, hasPending, err := a.telemetrySender.PendingSources()
	if err != nil {
		return fmt.Errorf("inspect pending Central telemetry batch: %w", err)
	}
	if hasPending {
		for _, source := range pendingSources {
			if source.Kind == "server" &&
				(source.Stream == "nginx_error_logs" && (!a.config.SystemLogTelemetryEnabled || !logsEnabled) ||
					!serverStreamAllowed(decisions, source.Stream)) {
				if err := a.telemetrySender.PurgePending(); err != nil {
					return fmt.Errorf("purge pending server telemetry after capability gate closed: %w", err)
				}
				return nil
			}
			if source.Kind == "application" &&
				(source.ApprovalID == "" ||
					source.ApprovalID != decisions[source.ApplicationID].ApprovalID ||
					((source.Stream == "application_logs" || source.Stream == "application_events") && !logsEnabled) ||
					!applicationStreamAllowed(decisions, source.ApplicationID, source.Stream)) {
				if err := a.telemetrySender.PurgePending(); err != nil {
					return fmt.Errorf("purge pending application telemetry after Central approval state changed or capability gate closed: %w", err)
				}
				return nil
			}
		}
	}

	inputs := make([]telemetry.InputRecord, 0, 500)
	emptyApplicationEvents := make(map[string][]string)

	serverLogsAllowed := a.config.SystemLogTelemetryEnabled && logsEnabled &&
		serverStreamAllowed(decisions, "nginx_error_logs")
	if serverMetricsAllowed || serverLogsAllowed {
		serverRecords, err := a.telemetrySpool.ReadBatch(10000)
		if err != nil {
			return fmt.Errorf("read server telemetry spool: %w", err)
		}
	serverRecordLoop:
		for _, record := range serverRecords {
			if len(inputs) >= telemetry.MaximumBatchRecords {
				break
			}

			switch record.EventType {
			case "server_metrics":
				if !serverMetricsAllowed {
					continue
				}
				data, err := json.Marshal(record.Payload)
				if err != nil {
					return fmt.Errorf("encode server metrics snapshot: %w", err)
				}
				inputs = append(inputs, telemetry.InputRecord{
					Stream:      "server_metrics",
					ObservedAt:  record.Timestamp,
					CollectedAt: record.Timestamp,
					Data:        data,
					Source: telemetry.Source{
						Kind:    "server",
						EventID: record.EventID,
					},
				})

				nginxData, err := json.Marshal(record.Payload.Nginx)
				if err != nil {
					return fmt.Errorf("encode Nginx metrics snapshot: %w", err)
				}
				inputs = append(inputs, telemetry.InputRecord{
					Stream:      "nginx_metrics",
					ObservedAt:  record.Timestamp,
					CollectedAt: record.Timestamp,
					Data:        nginxData,
					Source: telemetry.Source{
						Kind:    "server",
						EventID: record.EventID,
					},
				})
			case "nginx_error_logs":
				if !serverLogsAllowed {
					continue
				}
				if len(inputs)+len(record.Payload.NginxErrorLogs) > telemetry.MaximumBatchRecords {
					break serverRecordLoop
				}
				for index, entry := range record.Payload.NginxErrorLogs {
					raw, err := json.Marshal(entry)
					if err != nil {
						return fmt.Errorf("encode Nginx error log entry %d: %w", index, err)
					}
					normalized, err := logtelemetry.NormalizeNginxErrorLog(raw)
					if err != nil {
						return fmt.Errorf("validate Nginx error log entry %d: %w", index, err)
					}
					inputs = append(inputs, telemetry.InputRecord{
						Stream:      "nginx_error_logs",
						ObservedAt:  entry.Timestamp,
						CollectedAt: record.Timestamp,
						Data:        normalized,
						Source: telemetry.Source{
							Kind:    "server",
							EventID: record.EventID,
						},
					})
				}
			default:
				return fmt.Errorf("unsupported server spool event type %q", record.EventType)
			}
		}
	}

	for _, application := range agentState.Applications {
		if !applicationTelemetryAllowed(decisions, application.ApplicationID) {
			continue
		}

		decision := decisions[application.ApplicationID]
		maximumRecordsPerSnapshot := 0
		if hasCapability(decision.Capabilities, "application_metrics") {
			maximumRecordsPerSnapshot += 3
		}
		if hasCapability(decision.Capabilities, appmonitor.CapabilityDatabaseMonitoring) {
			maximumRecordsPerSnapshot += 2
		}
		if logsEnabled && hasCapability(decision.Capabilities, appmonitor.CapabilityApplicationLogs) {
			maximumRecordsPerSnapshot += 201
		}
		if hasCapability(decision.Capabilities, appmonitor.CapabilityQueueMonitoring) {
			maximumRecordsPerSnapshot++
		}
		if hasCapability(decision.Capabilities, appmonitor.CapabilitySchedulerMonitoring) {
			maximumRecordsPerSnapshot++
		}
		if maximumRecordsPerSnapshot == 0 {
			continue
		}

		remaining := telemetry.MaximumBatchRecords - len(inputs)
		maximumSnapshots := remaining / maximumRecordsPerSnapshot
		if maximumSnapshots <= 0 {
			break
		}
		applicationRecords, err := a.applicationSpool.ReadBatch(application.ApplicationID, maximumSnapshots)
		if err != nil {
			return fmt.Errorf("read application telemetry spool for %s: %w", application.ApplicationID, err)
		}
		for _, record := range applicationRecords {
			if record.ApprovalID == "" || record.ApprovalID != decision.ApprovalID {
				if err := a.applicationSpool.Clear(application.ApplicationID); err != nil {
					return fmt.Errorf("purge application telemetry after Central approval state mismatch for %s: %w", application.ApplicationID, err)
				}
				return fmt.Errorf("application telemetry for %s belongs to a different Central approval state and was discarded", application.ApplicationID)
			}

			inputCountBefore := len(inputs)
			source := telemetry.Source{
				Kind:          "application",
				ApplicationID: record.ApplicationID,
				ApprovalID:    record.ApprovalID,
				EventID:       record.EventID,
			}
			applicationID := record.ApplicationID

			if hasCapability(decision.Capabilities, "application_metrics") {
				data, err := json.Marshal(map[string]any{
					"timestamp": record.Timestamp,
					"health":    record.Payload.Health,
					"info":      record.Payload.Info,
					"metrics":   record.Payload.Metrics,
				})
				if err != nil {
					return fmt.Errorf("encode application metrics snapshot: %w", err)
				}

				inputs = append(inputs, telemetry.InputRecord{
					Stream:        "application_metrics",
					ObservedAt:    record.Timestamp,
					CollectedAt:   record.Timestamp,
					ApplicationID: &applicationID,
					Data:          data,
					Source:        source,
				})

				httpMetricInputs, err := buildApplicationHTTPMetricInputs(
					record.Payload.Metrics.Data,
					record.Timestamp,
					applicationID,
					source,
				)
				if err != nil {
					return fmt.Errorf("build application HTTP telemetry for %s: %w", application.ApplicationID, err)
				}
				inputs = append(inputs, httpMetricInputs...)

				if logsEnabled && hasCapability(decision.Capabilities, appmonitor.CapabilityApplicationLogs) &&
					record.Payload.Events.Status == appmonitor.StatusAvailable && len(record.Payload.Events.Data) > 0 {
					eventInputs, err := buildApplicationEventInputs(record, source)
					if err != nil {
						return fmt.Errorf("build application events for %s: %w", application.ApplicationID, err)
					}
					inputs = append(inputs, eventInputs...)
				}
			}

			if hasCapability(decision.Capabilities, appmonitor.CapabilityDatabaseMonitoring) &&
				(record.Payload.Database.Status == appmonitor.StatusAvailable || record.Payload.Database.Status == appmonitor.StatusDegraded) &&
				len(record.Payload.Database.Data) > 0 {
				databaseInputs, err := buildDatabaseTelemetryInputs(
					record,
					applicationID,
					source,
				)
				if err != nil {
					return fmt.Errorf("build database telemetry for %s: %w", application.ApplicationID, err)
				}

				inputs = append(inputs, databaseInputs...)
			}

			if hasCapability(decision.Capabilities, appmonitor.CapabilityQueueMonitoring) &&
				record.Payload.Queue.Status == appmonitor.StatusAvailable &&
				len(record.Payload.Queue.Data) > 0 {
				inputs = append(inputs, telemetry.InputRecord{
					Stream:        "queue_metrics",
					ObservedAt:    record.Timestamp,
					CollectedAt:   record.Timestamp,
					ApplicationID: &applicationID,
					Data:          append(json.RawMessage(nil), record.Payload.Queue.Data...),
					Source:        source,
				})

				queueJobData, err := extractAvailableMetricGroup(record.Payload.Queue.Data, "job_metrics")
				if err != nil {
					return fmt.Errorf("extract queue job metrics for %s: %w", application.ApplicationID, err)
				}
				if len(queueJobData) > 0 {
					inputs = append(inputs, telemetry.InputRecord{
						Stream:        "queue_jobs",
						ObservedAt:    record.Timestamp,
						CollectedAt:   record.Timestamp,
						ApplicationID: &applicationID,
						Data:          queueJobData,
						Source:        source,
					})
				}
			}

			if hasCapability(decision.Capabilities, appmonitor.CapabilitySchedulerMonitoring) &&
				record.Payload.Scheduler.Status == appmonitor.StatusAvailable &&
				len(record.Payload.Scheduler.Data) > 0 {
				inputs = append(inputs, telemetry.InputRecord{
					Stream:        "scheduler_metrics",
					ObservedAt:    record.Timestamp,
					CollectedAt:   record.Timestamp,
					ApplicationID: &applicationID,
					Data:          append(json.RawMessage(nil), record.Payload.Scheduler.Data...),
					Source:        source,
				})

				schedulerEventData, err := extractAvailableMetricGroup(record.Payload.Scheduler.Data, "task_metrics")
				if err != nil {
					return fmt.Errorf("extract scheduler event metrics for %s: %w", application.ApplicationID, err)
				}
				if len(schedulerEventData) > 0 {
					inputs = append(inputs, telemetry.InputRecord{
						Stream:        "scheduler_events",
						ObservedAt:    record.Timestamp,
						CollectedAt:   record.Timestamp,
						ApplicationID: &applicationID,
						Data:          schedulerEventData,
						Source:        source,
					})
				}
			}

			if a.config.LogTelemetryEnabled &&
				hasCapability(decision.Capabilities, appmonitor.CapabilityApplicationLogs) &&
				record.Payload.Logs.Status == appmonitor.StatusAvailable &&
				len(record.Payload.Logs.Data) > 0 {
				logInputs, err := buildApplicationLogInputs(record)
				if err != nil {
					return fmt.Errorf("normalize application log summary for %s: %w", application.ApplicationID, err)
				}
				inputs = append(inputs, logInputs...)
			}

			if len(inputs) == inputCountBefore &&
				hasCapability(decision.Capabilities, appmonitor.CapabilityApplicationLogs) &&
				(record.Payload.Logs.Status == appmonitor.StatusAvailable || record.Payload.Logs.Status == appmonitor.StatusUnsupported) {
				emptyApplicationEvents[record.ApplicationID] = append(
					emptyApplicationEvents[record.ApplicationID],
					record.EventID,
				)
			}
		}
	}

	for applicationID, eventIDs := range emptyApplicationEvents {
		if err := a.applicationSpool.Acknowledge(applicationID, eventIDs); err != nil {
			return fmt.Errorf("acknowledge empty application log collection for %s: %w", applicationID, err)
		}
	}

	acknowledged, err := a.telemetrySender.Send(
		ctx,
		agentState.CentralAgentID,
		agentState.AgentInstanceID,
		inputs,
	)
	if err != nil {
		var statusError *telemetry.HTTPStatusError
		if errors.As(err, &statusError) && statusError.StatusCode == http.StatusGone {
			return ErrControlPollRequired
		}
		return err
	}
	if len(acknowledged) == 0 {
		return nil
	}

	serverEventIDs := make([]string, 0, len(acknowledged))
	applicationEventIDs := make(map[string][]string)
	quarantinedCount := 0
	quarantineStatuses := make(map[int]int)
	for _, source := range acknowledged {
		if source.Quarantined {
			quarantinedCount++
			quarantineStatuses[source.QuarantineStatus]++
		}
		switch source.Kind {
		case "server":
			serverEventIDs = append(serverEventIDs, source.EventID)
		case "application":
			applicationEventIDs[source.ApplicationID] = append(applicationEventIDs[source.ApplicationID], source.EventID)
		default:
			return fmt.Errorf("unknown acknowledged telemetry source kind %q", source.Kind)
		}
	}

	if err := a.telemetrySpool.Acknowledge(serverEventIDs); err != nil {
		return fmt.Errorf("acknowledge completed server telemetry: %w", err)
	}
	for applicationID, eventIDs := range applicationEventIDs {
		if err := a.applicationSpool.Acknowledge(applicationID, eventIDs); err != nil {
			return fmt.Errorf("acknowledge completed telemetry for application %s: %w", applicationID, err)
		}
	}
	if err := a.telemetrySender.Complete(); err != nil {
		return fmt.Errorf("finalize telemetry batch: %w", err)
	}

	for _, source := range acknowledged {
		if source.QuarantineStatus == http.StatusGone {
			return ErrControlPollRequired
		}
	}

	a.logger.Info(
		"Telemetry delivery disposition persisted; local spool records acknowledged",
		"record_count", len(acknowledged),
		"quarantined_count", quarantinedCount,
		"quarantine_status_counts", quarantineStatuses,
	)
	return nil
}

type bridgeApplicationEventsPayload struct {
	Status string `json:"status"`
	Events []struct {
		Timestamp string `json:"timestamp"`
		EventType string `json:"event_type"`
		Severity  string `json:"severity"`
	} `json:"events"`
	DroppedTotal int `json:"dropped_total"`
}

func buildApplicationEventInputs(
	record appspool.Record,
	source telemetry.Source,
) ([]telemetry.InputRecord, error) {
	if len(record.Payload.Events.Data) == 0 {
		return nil, nil
	}

	var payload bridgeApplicationEventsPayload
	if err := json.Unmarshal(record.Payload.Events.Data, &payload); err != nil {
		return nil, fmt.Errorf("decode Bridge application events: %w", err)
	}
	if payload.Status != "available" {
		return nil, nil
	}
	if len(payload.Events) > 100 || payload.DroppedTotal < 0 || payload.DroppedTotal > 1000000000 {
		return nil, errors.New("Bridge application events exceed bounded limits")
	}

	allowedEvents := map[string]struct{}{
		"http_5xx_response":        {},
		"application_exception":    {},
		"queue_job_failed":         {},
		"scheduled_task_failed":    {},
		"outbound_http_failure":    {},
		"telemetry_events_dropped": {},
	}
	applicationID := record.ApplicationID
	inputs := make([]telemetry.InputRecord, 0, len(payload.Events)+1)

	appendEvent := func(timestamp time.Time, eventType string, severity string, droppedTotal int) error {
		if _, allowed := allowedEvents[eventType]; !allowed {
			return fmt.Errorf("unsupported application event type %q", eventType)
		}
		if severity != "error" && severity != "warning" {
			return fmt.Errorf("unsupported application event severity %q", severity)
		}

		contextFields := map[string]any{
			"event_type": eventType,
		}
		if droppedTotal > 0 {
			contextFields["dropped_total"] = droppedTotal
		}

		raw, err := json.Marshal(map[string]any{
			"timestamp": timestamp.UTC(),
			"level":     severity,
			"channel":   "laravel_application_events",
			"message":   "Laravel application event: " + eventType,
			"context":   contextFields,
		})
		if err != nil {
			return fmt.Errorf("encode application event: %w", err)
		}
		normalized, err := logtelemetry.NormalizeApplicationLog(raw)
		if err != nil {
			return fmt.Errorf("validate application event: %w", err)
		}
		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "application_events",
			ObservedAt:    timestamp.UTC(),
			CollectedAt:   record.Timestamp,
			ApplicationID: &applicationID,
			Data:          normalized,
			Source:        source,
		})
		return nil
	}

	for index, event := range payload.Events {
		timestamp, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil || timestamp.IsZero() {
			return nil, fmt.Errorf("Bridge application event %d has an invalid timestamp", index)
		}
		if err := appendEvent(timestamp, event.EventType, event.Severity, 0); err != nil {
			return nil, fmt.Errorf("Bridge application event %d: %w", index, err)
		}
	}

	if payload.DroppedTotal > 0 {
		if err := appendEvent(record.Timestamp, "telemetry_events_dropped", "warning", payload.DroppedTotal); err != nil {
			return nil, err
		}
	}

	return inputs, nil
}

func buildApplicationHTTPMetricInputs(
	metricsData json.RawMessage,
	observedAt time.Time,
	applicationID string,
	source telemetry.Source,
) ([]telemetry.InputRecord, error) {
	if len(metricsData) == 0 {
		return nil, nil
	}

	var payload struct {
		Metrics struct {
			Application struct {
				Metrics map[string]json.RawMessage `json:"metrics"`
			} `json:"application"`
		} `json:"metrics"`
	}

	if err := json.Unmarshal(metricsData, &payload); err != nil {
		return nil, fmt.Errorf("decode application metrics payload: %w", err)
	}

	requestMetrics := selectMetricValues(payload.Metrics.Application.Metrics, []string{
		"http_requests_total",
		"http_response_time_ms_count",
		"http_response_time_ms_sum",
		"http_response_time_ms_max",
	})
	errorMetrics := selectMetricValues(payload.Metrics.Application.Metrics, []string{
		"http_4xx_total",
		"http_5xx_total",
	})

	inputs := make([]telemetry.InputRecord, 0, 2)

	if len(requestMetrics) > 0 {
		data, err := json.Marshal(map[string]any{
			"metrics": requestMetrics,
		})
		if err != nil {
			return nil, fmt.Errorf("encode application HTTP request metrics: %w", err)
		}

		metricSet := "http_requests"
		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "application_http_requests",
			ObservedAt:    observedAt,
			CollectedAt:   observedAt,
			ApplicationID: &applicationID,
			MetricSet:     &metricSet,
			Data:          data,
			Source:        source,
		})
	}

	if len(errorMetrics) > 0 {
		data, err := json.Marshal(map[string]any{
			"metrics": errorMetrics,
		})
		if err != nil {
			return nil, fmt.Errorf("encode application HTTP error metrics: %w", err)
		}

		metricSet := "http_errors"
		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "application_http_errors",
			ObservedAt:    observedAt,
			CollectedAt:   observedAt,
			ApplicationID: &applicationID,
			MetricSet:     &metricSet,
			Data:          data,
			Source:        source,
		})
	}

	return inputs, nil
}

func extractAvailableMetricGroup(data json.RawMessage, key string) (json.RawMessage, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("decode monitoring payload: %w", err)
	}

	rawGroup := payload[key]
	if len(rawGroup) == 0 || string(rawGroup) == "null" {
		return nil, nil
	}

	var group struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rawGroup, &group); err != nil {
		return nil, fmt.Errorf("decode metric group status: %w", err)
	}

	if group.Status != "available" {
		return nil, nil
	}

	return append(json.RawMessage(nil), rawGroup...), nil
}

func selectMetricValues(metrics map[string]json.RawMessage, keys []string) map[string]json.RawMessage {
	selected := make(map[string]json.RawMessage, len(keys))

	for _, key := range keys {
		if value, exists := metrics[key]; exists {
			selected[key] = append(json.RawMessage(nil), value...)
		}
	}

	return selected
}

func buildDatabaseTelemetryInputs(
	record appspool.Record,
	applicationID string,
	source telemetry.Source,
) ([]telemetry.InputRecord, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(record.Payload.Database.Data, &payload); err != nil {
		return nil, fmt.Errorf("decode database probe payload: %w", err)
	}

	inputs := make([]telemetry.InputRecord, 0, 2)
	connectionsPayload := make(map[string]json.RawMessage)

	for _, field := range []string{
		"connections_status",
		"connection_count",
		"up_count",
		"down_count",
		"checked_at",
		"connections",
	} {
		if value, found := payload[field]; found {
			connectionsPayload[field] = append(json.RawMessage(nil), value...)
		}
	}

	if connections, found := connectionsPayload["connections"]; found &&
		len(connections) > 0 &&
		string(connections) != "null" {
		data, err := json.Marshal(connectionsPayload)
		if err != nil {
			return nil, fmt.Errorf("encode database connections telemetry: %w", err)
		}

		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "database_connections",
			ObservedAt:    record.Timestamp,
			CollectedAt:   record.Timestamp,
			ApplicationID: &applicationID,
			Data:          data,
			Source:        source,
		})
	}

	for _, field := range []string{
		"connections_status",
		"connection_count",
		"up_count",
		"down_count",
		"connections",
	} {
		delete(payload, field)
	}

	databaseMetricsData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode database probe metrics: %w", err)
	}

	var databaseMetric struct {
		Status    string `json:"status"`
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(databaseMetricsData, &databaseMetric); err != nil {
		return nil, fmt.Errorf("decode database metric status: %w", err)
	}
	if databaseMetric.Status != "ok" && databaseMetric.Status != "failed" {
		return nil, fmt.Errorf("unsupported database metric status %q", databaseMetric.Status)
	}

	if databaseMetric.ErrorCode != "unsupported_database_driver" &&
		databaseMetric.ErrorCode != "no_database_connections_configured" {
		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "database_metrics",
			ObservedAt:    record.Timestamp,
			CollectedAt:   record.Timestamp,
			ApplicationID: &applicationID,
			Data:          databaseMetricsData,
			Source:        source,
		})
	}

	return inputs, nil
}

func applicationTelemetryAllowed(
	decisions map[string]activation.GateDecision,
	applicationID string,
) bool {
	decision, found := decisions[applicationID]

	return found && decision.Enabled && hasApplicationMonitoringCapability(decision.Capabilities)
}

func serverStreamAllowed(
	decisions map[string]activation.GateDecision,
	stream string,
) bool {
	requiredCapability, found := telemetry.RequiredCapability(stream)
	if !found || !telemetry.IsServerStream(stream) {
		return false
	}

	for _, decision := range decisions {
		if decision.Enabled && hasCapability(decision.Capabilities, requiredCapability) {
			return true
		}
	}
	return false
}

func applicationStreamAllowed(
	decisions map[string]activation.GateDecision,
	applicationID string,
	stream string,
) bool {
	requiredCapability, found := telemetry.RequiredCapability(stream)
	if !found || telemetry.IsServerStream(stream) {
		return false
	}

	decision, found := decisions[applicationID]
	return found && decision.Enabled && hasCapability(decision.Capabilities, requiredCapability)
}

type bridgeApplicationLogPayload struct {
	Source  string `json:"source"`
	Entries []struct {
		Timestamp     string `json:"timestamp"`
		Level         string `json:"level"`
		ExceptionType string `json:"exception_type"`
		Fingerprint   string `json:"fingerprint"`
	} `json:"entries"`
}

func buildApplicationLogInputs(record appspool.Record) ([]telemetry.InputRecord, error) {
	var payload bridgeApplicationLogPayload
	if err := json.Unmarshal(record.Payload.Logs.Data, &payload); err != nil {
		return nil, fmt.Errorf("decode Bridge application log summary: %w", err)
	}
	if payload.Source != "laravel_application" {
		return nil, fmt.Errorf("unexpected Bridge application log source %q", payload.Source)
	}
	if len(payload.Entries) > 100 {
		return nil, errors.New("Bridge application log response exceeds 100 entries")
	}

	applicationID := record.ApplicationID
	inputs := make([]telemetry.InputRecord, 0, len(payload.Entries))
	for index, entry := range payload.Entries {
		if len(entry.Fingerprint) != 64 {
			return nil, fmt.Errorf("Bridge application log entry %d has an invalid fingerprint", index)
		}
		if _, err := hex.DecodeString(entry.Fingerprint); err != nil {
			return nil, fmt.Errorf("Bridge application log entry %d has a non-hex fingerprint", index)
		}

		message := "Laravel application error (unclassified)"
		contextFields := map[string]any{
			"fingerprint": entry.Fingerprint,
		}
		if entry.ExceptionType != "" {
			message = "Laravel exception: " + entry.ExceptionType
			contextFields["exception_type"] = entry.ExceptionType
		}

		raw, err := json.Marshal(map[string]any{
			"timestamp": entry.Timestamp,
			"level":     entry.Level,
			"channel":   payload.Source,
			"message":   message,
			"context":   contextFields,
		})
		if err != nil {
			return nil, fmt.Errorf("encode application log summary %d: %w", index, err)
		}

		normalized, err := logtelemetry.NormalizeApplicationLog(raw)
		if err != nil {
			return nil, fmt.Errorf("validate application log summary %d: %w", index, err)
		}

		inputs = append(inputs, telemetry.InputRecord{
			Stream:        "application_logs",
			ObservedAt:    record.Timestamp,
			CollectedAt:   record.Timestamp,
			ApplicationID: &applicationID,
			Data:          normalized,
			Source: telemetry.Source{
				Kind:          "application",
				ApplicationID: record.ApplicationID,
				ApprovalID:    record.ApprovalID,
				EventID:       record.EventID,
			},
		})
	}
	return inputs, nil
}
