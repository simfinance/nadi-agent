> **Current installation decision:** NADI Agent Core is installed independently using the standalone GitHub installer described in [Agent Core Installation Decision](../INSTALLATION-AND-RELEASE-CONTRACT.md). It is not installed by Composer or `php artisan nadi:install`. The Laravel Agent remains a separate Composer + Artisan installation and does not install Agent Core. The one-line installer is a target interface and must not be used until its script and release assets are published and verified. Historical procedures below are retained for audit/reference only.

# NADI Log and Event Telemetry Contract

Status: current approval-only contract for application logs, application events, and optional Nginx error logs.

## Global and local enablement

Central owns the global log-ingestion switch:

- `NADI_TELEMETRY_LOGS_ENABLED=false` by default.
- Control Poll returns this as `data.telemetry.logs_enabled`.
- Agent collects and sends log/event streams only when Central reports `logs_enabled=true` and the local Agent setting `NADI_AGENT_LOG_TELEMETRY_ENABLED=true`.
- The local Agent application-log setting defaults to `true`; the Central setting is the global gate. Setting the local Agent option to `false` disables application logs/events even when Central is enabled.
- The Agent does not collect the Bridge events endpoint while either log gate is disabled.

This prevents a disabled Central Loki/log-ingestion configuration from rejecting mixed telemetry batches and blocking numeric metrics.

Nginx/system error logs have an additional independent local opt-in:

- `NADI_AGENT_SYSTEM_LOG_TELEMETRY_ENABLED=true`
- `NADI_AGENT_NGINX_ERROR_LOG_PATH=/absolute/path/to/error.log`

System log telemetry is disabled by default and requires an explicit absolute path. It also requires the Central global log gate to be enabled.

## Stream capability and scope

| Stream | Central capability | Scope | Data destination |
|---|---|---|---|
| `application_events` | `application_metrics` | Application | Loki |
| `application_logs` | `application_logs` | Application | Loki |
| `nginx_error_logs` | `system_logs` | Server | Loki |

Central validates the Agent/application ownership relationship, approval state, stream capability, and scope before accepting a record. Server log records omit `application_id`. Application log/event records include the exact application UUID.

There are no signed Activation Grants, grant acknowledgements, enrollment tokens, or Agent bearer credentials in this contract. Central approval of an application enables the fixed standard monitoring capability set for that application.

## application_events payload

The Bridge event endpoint `GET /_nadi/v1/events` returns bounded event summaries. Supported event types include HTTP 5xx responses, application exceptions, queue job failures, scheduled task failures, outbound HTTP failures, and a dropped-event summary when the in-memory event queue has overflowed.

Each event contains a timestamp, event type, and severity. Exception messages and request payloads are not included. The Bridge bounds its in-memory event queue to 100 entries and reports dropped events.

The Agent normalizes these records into `application_events`. It emits no event record when the Bridge event group is unavailable or empty. This stream is log data and is accepted by Central only when global log ingestion is enabled.

## application_logs payload

The Bridge endpoint `GET /_nadi/v1/logs/application` returns sanitized exception summaries, not raw application log messages or stack traces.

Each normalized Central record contains timestamp, level, channel, message, and optional bounded context. The Agent maps the Bridge source marker `laravel_application` to the Central `channel`, derives the message from the exception type (or uses an unclassified-summary label), and carries the Bridge fingerprint and exception type in context. It does not reconstruct or claim to possess the original raw log message.

The Agent stores Bridge fingerprints in durable per-application deduplication state after the summary has been appended to the application spool. This avoids repeatedly sending the same summary across normal polls and restarts.

## nginx_error_logs payload

Each record's `data` contains timestamp, severity, message, and the fixed source value `nginx`. The message is bounded to 8,192 bytes. The Agent normalizes timestamps to UTC and maps Nginx aliases `emerg`, `crit`, and `warn` to `emergency`, `critical`, and `warning`.

The collector reads incrementally from a durable file cursor. It advances the cursor only after entries have been appended to the durable server spool. The default per-poll limit is 20 entries and the read window is 1 MiB. If rotation/truncation makes the unread cursor unsafe, collection fails closed and does not advance the cursor. The collector is read-only and does not modify Nginx or logrotate configuration.

## Redaction and limitations

The Agent and Central redact common authorization, Bearer, cookie, password, token, API-key, secret, and credential patterns. Sensitive context keys are replaced with `[REDACTED]`.

**Redaction is best-effort, not exhaustive.** It cannot guarantee detection of every secret or personally identifying value.

Unsupported endpoints, unavailable sources, and empty event groups are not replaced by synthetic data. Queue and scheduler dedicated streams remain aggregate metric groups, not individual job/task event histories.
