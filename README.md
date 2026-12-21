# NADI Agent Core

> **Authoritative architecture:** [NADI Technical Decision v1.0](docs/NADI-TECHNICAL-DECISION-v1.0.md). This README and the host-side contracts must remain consistent with it.

NADI Agent Core is the host-level collector for Linux servers. It collects and sends its own matrices directly to NADI Central.

## Responsibilities

- Server and operating-system metrics.
- Process and service metrics.
- Nginx service metrics.
- Server-side logs, including Nginx logs.
- Bounded local buffering and retry for its own telemetry.

Agent Core does not own Laravel application metrics and is not a relay for NADI Laravel Agent.

## Installation

The supported customer installation path is:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Artisan installer provisions the required Agent Core service and integration. Installation registers the producer but does not activate monitoring.

## Approval and delivery

- Central administrator approval is required before host telemetry is sent.
- Agent Core uses its public `agent_instance_id` as an identifier, not as a secret.
- Agent Core sends its own telemetry directly to Central over HTTPS/TLS.
- Pending, rejected, suspended, or inactive producer scopes do not send telemetry.
- Temporary delivery failures are retried from the local spool.

No enrollment token, per-agent bearer credential, Ed25519 signing, signed Activation Grant, or complex key lifecycle is required.

See [Approval-Only Runtime Contract](docs/APPROVAL-ONLY-RUNTIME-CONTRACT.md) and [NADI Technical Decision v1.0](docs/NADI-TECHNICAL-DECISION-v1.0.md).
