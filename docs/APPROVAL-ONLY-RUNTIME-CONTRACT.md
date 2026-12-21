# NADI Agent Core Runtime Contract

> **Authority:** [NADI Technical Decision v1.0](NADI-TECHNICAL-DECISION-v1.0.md). This contract is limited to Agent Core behavior and must not redefine the cross-repository architecture.

## Installation

The supported customer installation path is:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Artisan installer provisions the required host Agent Core and Laravel Agent integration where applicable. No separate enrollment-token ceremony, signing-key setup, bearer credential bootstrap, or manual activation step is part of installation.

## Identity and approval

- Agent Core has a stable public `agent_instance_id` used to associate its registration and telemetry.
- The identifier is not a secret or bearer credential.
- Installation registers the producer in a pending state.
- A Central administrator approves the Agent Core before host telemetry is accepted.
- Agent Core checks the current Central control/approval state and sends no host telemetry while pending, rejected, suspended, or inactive.

## Collection and delivery

Agent Core collects and sends its own host-level telemetry directly to Central:

- Server and operating-system matrices.
- Process and service matrices.
- Nginx service metrics.
- Server-side logs, including Nginx logs.

Agent Core may maintain its own bounded local spool and retry its own failed deliveries. It must not collect, package, or relay Laravel Agent application telemetry as a prerequisite for application monitoring. Laravel Agent is an independent producer and sends its own application telemetry directly to Central.

## Transport and security

- Agent-to-Central communication uses HTTPS/TLS.
- Central validates producer registration, approval state, stream, payload shape, and scope.
- No Ed25519 signing, signed Activation Grant, enrollment token, per-agent bearer credential, credential rotation workflow, or mandatory source-IP allowlist is required.
- Do not add a custom cryptographic identity protocol.

## Runtime behavior

- Control polling may continue while telemetry is disabled so the Agent can learn when an administrator approves, suspends, or deactivates it.
- Telemetry is sent only for approved and active host scopes.
- Temporary delivery failures are retried without silently discarding pending data.
- Collection capabilities unavailable on the host are reported as unavailable, not represented by fabricated values.

## Migration note

Some current implementation paths may still gather application data through the local Laravel Bridge and submit it from Agent Core. That behavior is not the target architecture. It must be removed from the application telemetry delivery path as Laravel Agent's direct Central sender is implemented.
