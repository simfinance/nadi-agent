> **Authoritative architecture:** [NADI Technical Decision v1.0](docs/NADI-TECHNICAL-DECISION-v1.0.md). This document governs the cross-repository roles, independent direct telemetry delivery by Agent Core and Laravel Agent, Central approval, installation, and the intentionally simple security model. If any statement below conflicts with it, the technical decision takes precedence.

# NADI Agent

The NADI Agent is the server-side monitoring process. Install one Agent per Linux server; it can monitor multiple registered Laravel applications on that host.

## Installation and registration

The supported customer installation path is the private Composer package and Laravel Artisan installer:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The installer downloads the release manifest and Agent binary over HTTPS, installs the Agent service and root-owned provisioning helper, then registers the server and its applications with NADI Central.

There is no NADI APT repository or separate bootstrap package. Release artifacts are delivered over HTTPS without a release signature or publisher checksum. The installer does not request an enrollment token, bearer token, application credential, or Central source-IP allowlist. Installation may run as root or through ordinary sudo authorization.

## Approval gate

1. The Agent registers using its public `agent_instance_id`.
2. Central keeps the Agent and its applications pending.
3. The Agent continues control polling; operational telemetry remains stopped.
4. A Central administrator approves each application registration. Server-level collection starts when at least one application on that Agent is approved and monitoring enabled.
5. The Agent starts collecting application telemetry only for each application Central reports approved and monitoring enabled.

All Agent-to-Central communication is outbound HTTPS initiated by the Agent. Central does not pull telemetry from application servers. There is no bearer credential or Activation Grant in this flow.

## Multi-application model

- One Agent service runs per server.
- Each Laravel application has a distinct Central application identity and Bridge configuration.
- Each application must use a distinct non-root PHP-FPM runtime UID and GID so its local Bridge configuration remains isolated.
- The Agent collects host-level metrics once per server and application-level metrics separately for each approved application.
- The root-owned local handoff broker publishes only the current approval/activation state to the matching Bridge configuration. It does not distribute application credentials.

## Telemetry

The Agent sends only data returned by real collectors; unavailable sources are marked unavailable and are not replaced with fabricated values.

- Server: CPU, memory, load, uptime, disk/filesystem, network, and host information.
- Laravel: health, HTTP request/error/runtime metrics, database probes, queue and scheduler metrics, and allowlisted custom metrics.
- Application events: bounded event records for HTTP 5xx responses, exceptions, queue/scheduler failures, and outbound HTTP failures. Event payloads contain only event type, timestamp, and severity.
- Logs/events: application logs and events are collected only when Central Control Poll reports `telemetry.logs_enabled=true` and local `NADI_AGENT_LOG_TELEMETRY_ENABLED=true`. The Central switch defaults to false; system/Nginx logs additionally require the explicit system-log opt-in and log path.
- Nginx status and error-log collection depend on the source endpoint/path being available and configured.

Custom application metrics are allowlisted by the Bridge configuration. No arbitrary labels are accepted, keeping metric cardinality bounded.

## Runtime

The Agent service runs as the dedicated non-root `nadi-agent` account. The privileged installer/helper provisions systemd units, local state, Bridge mappings, and the root-owned activation-state broker.

A new Agent starts with Central status `pending`. Approving its first application registration also changes the Agent status to `approved`; every application remains independently gated. The Agent performs no operational collection or telemetry delivery while its Agent status is pending. The local spool preserves pending telemetry for retry after approval or temporary connectivity loss.

## Development and validation

```bash
go test ./...
go test -race ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build ./cmd/nadi-agent
GOOS=linux GOARCH=arm64 go build ./cmd/nadi-agent
```

A real-host installation and Central approval test is still required in the target environment; CI validates the individual enrollment, control-poll, approval-gate, provisioning, and telemetry components.
