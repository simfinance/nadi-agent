# NADI Agent — Approval-Only Runtime Contract

Status: Current implementation contract for the Composer + Artisan installation and Agent-to-Central lifecycle. This document reflects the current implementation in the three NADI repositories and supersedes older enrollment-token, credential, Activation Grant, signed-release, and APT-bootstrap designs.

## Supported installation path

The only supported customer installation path is:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel package downloads the plain JSON release manifest and matching Agent binary over HTTPS, installs the Agent and its root-owned provisioning helper, provisions the systemd service and per-application Bridge mappings, registers the server and applications with Central, and starts the Agent in pending-approval mode.

The installer can run as root or as a deployment user with ordinary sudo authorization. The Agent service itself runs as the dedicated non-root `nadi-agent` account.

There is no supported NADI APT repository, separate APT bootstrap package, enrollment token, Agent/application bearer credential, Central source-IP allowlist, release signature, publisher checksum, or Activation Grant in this flow. HTTPS certificate validation remains enabled.

## Identity and enrollment

- One Agent is installed per Linux server.
- One Agent can register up to 20 Laravel applications in an enrollment request.
- `agent_instance_id` is a public UUID identity, not a secret or authentication credential.
- Enrollment is initiated by the Agent and sent to Central over HTTPS.
- Enrollment includes a request UUID, server metadata, Agent identity/version metadata, and application metadata.
- Central creates a new Agent with status `pending` (or reuses the existing Agent without downgrading an already approved status) and registers each new application as pending.
- Central returns server, Agent, application and endpoint identity metadata; it does not issue bearer credentials or grants.
- Re-running enrollment with the same Agent instance identity reuses the registered Agent. Application keys must remain associated with that Agent.

The current Central implementation does not require an enrollment token. The public identity model deliberately accepts the documented trade-off that an Agent instance UUID is not proof of cryptographic authenticity.

## Approval and monitoring gate

1. The Agent registers the server and applications.
2. Central stores registrations as pending; application activation remains pending and monitoring remains dormant.
3. The Agent polls the Control API every 30 seconds using `agent_instance_id`.
4. A Central administrator approves an application registration through the administrative workflow. The first approved application also changes its parent Agent status from `pending` to `approved`; every application remains independently gated.
5. Control Poll reports the application registration, activation and monitoring states, plus `monitoring_enabled`.
6. Operational collection and telemetry delivery start only when Central reports registration approved, activation active, monitoring active, and monitoring enabled.

Before approval, the Agent performs only enrollment and Control Poll. It does not collect host metrics, call Laravel monitoring endpoints, probe databases, inspect queues/scheduler, collect logs/events, or send operational telemetry.

All Agent-to-Central communication is outbound HTTPS initiated by the Agent. Central does not pull telemetry from application servers.

## Telemetry scope and current implementation

The Agent runtime and Central telemetry authorization both require Agent status `approved`. The first approved application changes the Agent to `approved`; server-level telemetry is then collected once per server after at least one attached application is approved and active. Application telemetry is scoped to the exact Central application UUID and remains independently gated.

The current Central registry and Go Agent capability mapping support these streams:

| Scope | Stream | Capability | Runtime source |
|---|---|---|---|
| Server | `server_metrics` | `server_metrics` | CPU, memory, disk/filesystem, network, load, uptime and host metadata |
| Server | `nginx_metrics` | `server_metrics` | Nginx process/service state; HTTP status/metrics endpoint is unavailable unless configured |
| Server | `nginx_vhost_metrics` | `server_metrics` | Central mapping exists; no Agent collector source is currently wired |
| Server | `nginx_error_logs` | `system_logs` | Optional configured Nginx error-log file; disabled by default |
| Application | `application_metrics` | `application_metrics` | Bridge health, information, runtime and application metrics |
| Application | `application_http_requests` | `application_metrics` | Real HTTP request counters and response-time aggregates when present |
| Application | `application_http_errors` | `application_metrics` | Real HTTP 4xx/5xx counters when present |
| Application | `application_events` | `application_metrics` | Bounded Bridge events: HTTP 5xx, exceptions, queue/scheduler failures, outbound HTTP failures and dropped-event summary |
| Application | `application_logs` | `application_logs` | Redacted application log summaries when enabled |
| Application | `database_metrics` | `database_monitoring` | Actual Laravel-context database probe result |
| Application | `database_connections` | `database_monitoring` | Per-connection probe states when present |
| Application | `queue_metrics` | `queue_monitoring` | Queue worker and queue metric response |
| Application | `queue_jobs` | `queue_monitoring` | Available Bridge `job_metrics` aggregate |
| Application | `scheduler_metrics` | `scheduler_monitoring` | Scheduler heartbeat and scheduler metric response |
| Application | `scheduler_events` | `scheduler_monitoring` | Available Bridge `task_metrics` aggregate |

Central recognizes `nginx_vhost_metrics`, `nginx_access_logs`, and `nginx_http_requests`, but none has a capability mapping or live Agent collector source. Central rejects these streams rather than storing them. They are not part of the current supported metric matrix; do not fabricate their data.

The Bridge event collector bounds its in-memory event queue to 100 entries. Event records contain timestamp, event type and severity; exception messages and request payloads are not included. Queue and scheduler dedicated streams currently carry aggregate metric groups, not individual job/task event histories.

Central exposes its global log-ingestion setting as `data.telemetry.logs_enabled` in Control Poll; it defaults to false. Application logs and events are collected only when Central reports logs enabled and the local Agent setting `NADI_AGENT_LOG_TELEMETRY_ENABLED=true` (local default true). Nginx/system logs additionally require `NADI_AGENT_SYSTEM_LOG_TELEMETRY_ENABLED=true` and an explicit `NADI_AGENT_NGINX_ERROR_LOG_PATH`; they are disabled by default.

## Data handling and delivery

- Agent emits only actual collector/Bridge output.
- Unavailable sources remain unavailable; no placeholder counters or fabricated events are sent.
- Application telemetry includes the exact `application_id`; server telemetry omits it.
- The Agent uses a bounded local spool, stable record/batch identifiers, per-scope/per-stream sequence numbers, bounded retry/backoff and acknowledgement validation.
- Central validates Agent ownership, application ownership, approval/active state, stream capability and scope before accepting telemetry.
- Log streams are redacted and validated by Central before persistence.
- Agent does not send bearer Authorization headers for enrollment, Control Poll or telemetry.

## Multi-application isolation

Each Laravel application receives its own Bridge configuration and activation-state handoff. Distinct non-root PHP-FPM runtime UID/GID values are required to provide OS-level isolation between applications. If applications share a PHP-FPM UID, they share that operating-system trust boundary.

## Current verification and remaining operational acceptance

The latest CI workflows for Central, Go Agent and Laravel Bridge have completed successfully on their respective current `main` commits. CI covers component and integration tests, formatting/linting, race tests and supported Go builds.

CI does not prove installation on the production target host. A real-host acceptance run is still required to verify:

1. Composer installation and `php artisan nadi:install` as root and as a sudo-authorized deployment user.
2. Agent service ownership and non-root runtime.
3. Registration appears pending in Central.
4. No operational collector or telemetry runs while pending.
5. Admin approval changes Control Poll state.
6. Agent starts collection only after approval.
7. Central receives and persists real telemetry records with the correct server/application scope.
8. Additional applications reuse the same Agent and remain independently gated.

Do not claim this real-host acceptance has passed until it has been executed against the target Central and a representative Laravel host.
