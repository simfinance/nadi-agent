# NADI Central Contract Verification

Status: Current contract reviewed against `simfinance/nadi-central` main. This replaces the older enrollment-token, credential, signed Activation Grant, and signed-release contract.

## Enrollment

Central exposes:

`POST /api/v1/nadi/agent/enroll`

The request contains:

- `request_id`: UUID.
- `server`: hostname and optional IP/OS/architecture metadata.
- `agent`: public `agent_instance_id` UUID, Agent version and protocol version.
- `applications`: 1–20 application entries containing application key, name, environment, base URL, and optional framework/PHP version.

There is no enrollment token or Authorization bearer credential.

Central identifies an existing Agent by `agent_instance_id`. It creates a server and Agent record with status `pending` for a new identity, or reuses the existing Agent identity without downgrading an already approved status. Each application key must belong to the same Agent; a key already attached to another Agent is rejected. Applications are created pending, activation pending and monitoring dormant. Central stores the application base URL with the `/_nadi/v1` endpoint prefix.

The response contains server ID, Agent ID, Agent instance ID, Control Poll URL/interval, and per-application IDs, keys, names, registration/activation/monitoring states and endpoint URLs. It does not return Agent or application credentials.

## Control Poll

Central exposes:

`POST /api/v1/nadi/agent/control/poll`

The request contains only `agent_instance_id`. It is rate-limited and does not require a bearer token.

The response contains Agent identity/status/version, a 30-second poll interval, application registration/activation/monitoring state, and `telemetry.logs_enabled` from Central's `NADI_TELEMETRY_LOGS_ENABLED` configuration. `monitoring_enabled` is true only when registration is approved, activation is active, monitoring is active, and the application is not suspended. The Agent requires both this Central log switch and its local `NADI_AGENT_LOG_TELEMETRY_ENABLED` option before collecting log/event streams.

The Agent continues Control Poll while applications are pending. This is control-plane status polling, not operational heartbeat or telemetry.

## Administrator approval

Approval is a manual Central administrative action on an application registration. Approving the first application also changes its parent Agent status to `approved`; additional applications remain independently pending until separately approved. Pending applications remain dormant. The Agent does not start operational collection merely because enrollment succeeded. It starts only after Control Poll reports approved/active state and monitoring enabled.

Server-scoped telemetry is accepted when the Agent Core installation state is `installed` and the parent Agent status is `approved`; no Laravel application needs to be enrolled or approved for this host-only scope. Application-scoped telemetry is independently accepted only when it references an application owned by the Agent and that exact application is approved, active, and not suspended. Agent Core approval does not approve any Laravel application.

## Telemetry ingestion

Central exposes:

`POST /api/v1/nadi/agent/telemetry/batches`

The batch includes `agent_instance_id`, batch identity, protocol version, timestamps and records. The Agent sends it over HTTPS without a bearer Authorization header.

Central validates that the Agent is installed and has status `approved`, plus the record schema, recognized stream, capability mapping, server/application scope, application ownership and approval/active state. A recognized stream without an approved capability mapping is rejected and is not persisted. Log streams pass Central sanitization before ingestion.

The current 15 mapped streams and two recognized-but-unmapped streams are documented in [the telemetry stream matrix](https://github.com/simfinance/nadi-central/blob/main/docs/api/telemetry-stream-matrix-v1.0.md) in the Central repository.

## Agent Core release distribution

Agent Core release distribution is independent of Central. The standalone installer is intended to retrieve the matching Linux AMD64/ARM64 binary and SHA-256 checksum from GitHub Releases over HTTPS. It verifies the checksum before installing the artifact. Central does not host Agent Core binaries and does not issue release signatures, enrollment tokens, or installer credentials.

The release workflow and installer must be published and validated before the one-line customer command is advertised as executable.

## Laravel package distribution

NADI Laravel Agent is distributed separately as the Composer package `nadi/laravel-agent`. Its Artisan installer registers the Laravel application producer directly with Central. It does not install or require Agent Core.

## Communication direction

Enrollment, Control Poll and telemetry delivery are all initiated by the Agent or the Laravel installer. Operational telemetry is Agent-push. Central does not pull telemetry from application servers.

## Current implementation boundary

The latest CI workflows for Central, Go Agent and Laravel Bridge have passed. This is component/CI evidence, not a production-host acceptance result. Real-host validation of installation, pending approval, approval transition, first telemetry delivery and Central persistence remains required.
