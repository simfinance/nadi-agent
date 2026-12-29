# NADI Agent Core

> **Architecture authority:** [NADI Technical Decision v1.0](docs/NADI-TECHNICAL-DECISION-v1.0.md).
> **Installation authority:** [Agent Core Installation Decision](docs/INSTALLATION-AND-RELEASE-CONTRACT.md).

NADI Agent Core is the standalone host-level telemetry producer for supported Linux servers. It collects server/OS, process/service, Nginx, and server-side log matrices and sends them directly to NADI Central.

Agent Core is independent from NADI Laravel Agent. It is not installed by Composer or Artisan and is not a relay for Laravel application telemetry.

## Responsibilities

- Server and operating-system metrics.
- Process and service metrics.
- Nginx service metrics.
- Server-side logs, including Nginx logs.
- Bounded local buffering and retry for its own telemetry.
- Central registration and control polling for its own approval scope.

## Installation

The approved target customer command is:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

**Availability:** the standalone installer and tagged-release workflow are implemented, and disposable Ubuntu 24.04/systemd lifecycle tests have passed on AMD64 and ARM64. The command is still not production-ready until a compatible release is published with both binaries and `SHA256SUMS`, and enrollment/approval/telemetry is validated against the live Central deployment. Older release assets belong to the retired provisioning architecture and must not be used with this installer.

The installer detects Ubuntu/systemd and the supported CPU architecture, downloads the matching binary, verifies its SHA-256 checksum, configures a non-root system service, and registers Agent Core with Central. A new registration remains pending until a Central administrator approves it.

The same script supports `--update`, `--status`, and `--uninstall`. Uninstall removes the service and program binary but preserves configuration, identity, state, and telemetry spool by default.

### Central activation

1. Sign in to NADI Central as an administrator.
2. Open **Management → Agent Core Approval** (`/management/agent-approvals`).
3. Find the new server by hostname and `agent_instance_id`. Agent Core-only registrations correctly show **0 applications**.
4. Select **Approve**. This enables host telemetry only; Laravel application approvals remain independent.
5. Agent Core receives the approval through its regular Control Poll and begins sending host telemetry automatically.
6. Check the service with `sudo systemctl status nadi-agent` and logs with `sudo journalctl -u nadi-agent -f`.

The Central page also provides **Suspend** and **Reactivate** controls for the Agent Core host telemetry scope.

### Laravel Agent is installed separately

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

This installs only the Laravel application telemetry producer. It does not install or require Agent Core. Both producers send their own telemetry directly to Central.

## Approval and delivery

Agent Core runtime no longer includes the legacy privileged provisioning helper, Laravel Bridge handoff broker, or Laravel application collector/spool. Its executable runtime is limited to host collection, Central control polling, and direct host telemetry delivery. Laravel application collection and delivery remain the responsibility of the independently installed NADI Laravel Agent.

The development binary supports direct host registration with:

```bash
nadi-agent --enroll
```

Registration sends the server identity and public `agent_instance_id` with `core_installed=true`; it does not submit Laravel application manifests. The registration remains pending until Central approval. The runtime polls Central and opens the host telemetry gate only when the Agent Core is both installed and approved.

- Central administrator approval is required before host telemetry is sent.
- Agent Core uses its public `agent_instance_id` as an identifier, not as a secret.
- Agent Core sends its own telemetry directly to Central over HTTPS/TLS.
- Pending, rejected, suspended, or inactive producer scopes do not send telemetry.
- Temporary delivery failures are retried from the local spool.

No enrollment token, per-agent bearer credential, Ed25519 signing, signed Activation Grant, or complex key lifecycle is required.

See [Agent Core Installation Decision](docs/INSTALLATION-AND-RELEASE-CONTRACT.md), [Live Central Trial Runbook](docs/LIVE-CENTRAL-TRIAL.md), [Approval-Only Runtime Contract](docs/APPROVAL-ONLY-RUNTIME-CONTRACT.md), and [NADI Technical Decision v1.0](docs/NADI-TECHNICAL-DECISION-v1.0.md).
