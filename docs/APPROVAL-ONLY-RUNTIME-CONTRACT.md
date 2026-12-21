# NADI Agent Core Runtime Contract

> **Authority:** [NADI Technical Decision v1.0](NADI-TECHNICAL-DECISION-v1.0.md).
> **Installation authority:** [Agent Core Installation Decision](INSTALLATION-AND-RELEASE-CONTRACT.md).

## Installation

Agent Core is installed independently from Laravel applications. Its approved target customer interface is:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

This command is a target interface only. It must not be used until the installer script and matching GitHub Release artifacts are published and verified. The published installation procedure must select the supported AMD64/ARM64 artifact, verify its SHA-256 checksum, install the non-root system service, and register Agent Core with Central.

The Laravel application producer is installed separately:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel package installer must not install, upgrade, configure, or require Agent Core.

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

- The Agent Core registration request sets `agent.core_installed=true` and sends an empty applications array.
- Agent Core registration does not discover, enroll, probe, collect, or relay Laravel application telemetry.
- The development CLI registration command is `nadi-agent --enroll`; the standalone customer installer is not yet published.
- Host telemetry collection is gated by the Agent Core registration status and installation state returned by Central.
- The runtime does not publish Laravel Bridge activation handoff state.
- The legacy privileged provisioning helper, Bridge handoff broker, application collector, and application spool are removed from the Agent Core executable source tree.
- Agent Core telemetry delivery accepts only host/server sources. Any legacy pending application-scope delivery is purged rather than relayed.
- Control polling may continue while telemetry is disabled so the Agent can learn when an administrator approves, suspends, or deactivates it.
- Telemetry is sent only for approved and active host scopes.
- Temporary delivery failures are retried without silently discarding pending data.
- Collection capabilities unavailable on the host are reported as unavailable, not represented by fabricated values.
