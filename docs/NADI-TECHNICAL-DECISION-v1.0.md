# NADI Technical Decision v1.0

- Status: **Authoritative**
- Decision date: 2026-12-21
- Applies to: NADI Central, NADI Agent Core, and NADI Laravel Agent
- Supersedes: earlier cross-repository architecture and activation decisions wherever they conflict with this document.

## 1. Purpose and core model

NADI has three cooperating products:

1. **NADI Central** is the control plane and monitoring destination. It lets administrators approve or deactivate agents and applications, receives telemetry sent by agents, stores the received matrices, and presents analysis and monitoring information.
2. **NADI Agent Core** collects host-level matrices: server/OS resources, processes and services, Nginx service metrics, and server-side logs including Nginx logs. It sends the data it collects directly to NADI Central.
3. **NADI Laravel Agent** collects application-level matrices available from each Laravel application: application/runtime health, Laravel/PHP details, database probes, queue and scheduler status/metrics, application events, and application logs. It sends the data it collects directly to NADI Central.

**Each agent is an independent telemetry producer.** Agent Core sends its own host data. Laravel Agent sends its own application data. Neither agent acts as a proxy, relay, or mandatory transport for the other. Central receives the two data sources independently and correlates them using the registered server, agent, and application relationships.

## 2. Installation

NADI Agent Core and NADI Laravel Agent have separate installation paths.

**NADI Agent Core** is a standalone Linux service. Its approved target customer command is:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

This command is a target interface only. It must not be used until the standalone installer, release workflow, and matching AMD64/ARM64 GitHub Release assets have been published and validated. The installer must detect the supported platform, download the matching binary, verify its SHA-256 checksum, install the non-root system service, and register Agent Core with Central.

**NADI Laravel Agent** is installed independently inside each Laravel application:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel installer installs and registers only that Laravel application producer. It must not download, install, upgrade, configure, or require Agent Core.

Both producers are independently registered, approved, and operated. Installing one does not install or approve the other. Neither is a relay for the other.

## 3. Registration, approval, and activation

1. Installation registers the Agent Core/server and the Laravel application or applications with Central.
2. New registrations begin in a pending state.
3. A Central administrator reviews and approves the Agent Core and the relevant application registrations.
4. Each agent checks its own approval/monitoring state with Central.
5. An agent sends telemetry only when Central indicates that the corresponding agent and data scope are approved and active.
6. Revocation, suspension, or deactivation at Central stops the affected telemetry scope.

Agent Core approval does not automatically approve every Laravel application. Application approval remains independently controlled by the Central administrator.

## 4. Direct telemetry paths

The required data paths are:

```text
NADI Agent Core --------------------> NADI Central
  host/server matrices                 receive, store, analyze
  Nginx/service matrices
  server and Nginx logs

NADI Laravel Agent ----------------> NADI Central
  Laravel/application matrices         receive, store, analyze
  database/queue/scheduler matrices
  application events and logs
```

Central must accept and identify telemetry from each producer independently. Telemetry must identify its originating agent and, where relevant, its application. Central must validate that the sender is registered and that the sender and target application/scope have been approved and remain active.

The local Laravel Bridge may be used for local collection integration where needed, but it is not the Central telemetry transport and must not make Agent Core responsible for forwarding Laravel Agent telemetry.

## 5. Security: intentionally simple and proportionate

NADI must not introduce security mechanisms that add operational burden without being required by this model.

Required baseline:

- Use HTTPS/TLS for agent-to-Central communication.
- Use a stable public agent instance identifier to associate incoming telemetry with its registration. The identifier is an identifier, **not a secret or bearer credential**.
- Validate registration, agent ownership, application association, approval, activation, payload shape, and reasonable payload size at Central.
- Keep administrative authentication for Central's human users.
- Do not send telemetry for a pending, rejected, suspended, or inactive scope.

Explicitly out of scope:

- Ed25519 or other payload signing.
- Signed Activation Grants.
- Enrollment tokens or one-time bootstrap secrets.
- Per-agent or per-application bearer credentials.
- Credential rotation/key lifecycle workflows for agents.
- Mandatory source-IP allowlists or elaborate challenge-response protocols.
- Release-signature infrastructure as a prerequisite for installation.

Do not replace the removed mechanisms with a similarly complex custom protocol. The accepted public-identifier model has a known trade-off: an identifier alone does not prove cryptographic sender identity. This is an intentional simplicity decision. HTTPS, registration checks, approval gates, payload validation, and administrative controls are the proportionate baseline.

## 6. Responsibility boundaries

### NADI Central

- Register and display Agent Core and Laravel application/agent registrations.
- Let administrators approve, suspend, deactivate, or reject them.
- Provide a lightweight control/status response to agents.
- Receive host and application telemetry independently.
- Validate scope and approval before accepting data.
- Store, query, correlate, analyze, and display the available telemetry.
- Apply retention and downstream observability integrations.

### NADI Agent Core

- Collect host/server, OS, process/service, Nginx, and server-log matrices.
- Maintain a local queue/spool and retry its own failed deliveries.
- Send its own batches directly to Central.
- Observe Central approval/control state before sending.
- Never be the required relay for Laravel application telemetry.

### NADI Laravel Agent

- Install through Composer and `php artisan nadi:install`.
- Collect available Laravel/application, PHP runtime, database, queue, scheduler, event, and application-log matrices.
- Maintain/retry its own pending telemetry where needed.
- Send its own batches directly to Central.
- Observe its own application approval/control state before sending.
- Remain independently operable as a telemetry producer; it must not require Agent Core to forward its data.

## 7. Delivery and data handling

- Delivery is outbound from each agent to Central.
- Transient network or Central errors must not silently discard unsent data; use a bounded local queue/spool and retry.
- Batches must be bounded and validated. Central should acknowledge accepted batches so agents can safely advance their local delivery state.
- Duplicate delivery must be safe to handle through stable batch/record identifiers or equivalent idempotency.
- Collect only data required for monitoring. Bound log volume and redact obvious secrets such as passwords, tokens, cookies, and authorization headers.
- Do not collect application request bodies, credentials, or unrestricted environment values as telemetry.
- Collection capabilities that are unavailable on a host/application should report unavailable rather than fabricate values.

## 8. Protocol and compatibility

- Central is the source of truth for registration and approval state.
- Agent Core and Laravel Agent each use their own producer identity and direct Central delivery path.
- Central must distinguish host-scoped records from application-scoped records and validate the correct ownership/scope.
- Changes to the telemetry envelope or stream names must be reflected in the Central API contract, both agent implementations, tests, and the stream matrix.
- Do not reintroduce an Agent-Core-only transport model for application telemetry.

## 9. Installation and operational acceptance

A release is not considered complete until these behaviors are tested:

1. Agent Core installs through its standalone GitHub installer (once published), while each Laravel application installs independently through Composer and `php artisan nadi:install`; neither path installs or requires the other producer.
2. Installation registers the producer(s) but leaves them pending until administrator approval.
3. Pending or suspended Agent Core cannot send host telemetry.
4. Pending or suspended Laravel Agent/application cannot send application telemetry.
5. Once approved, Agent Core sends host/Nginx/server-log data directly to Central.
6. Once approved, Laravel Agent sends application/database/queue/scheduler/event/log data directly to Central without Agent Core forwarding it.
7. Central can distinguish and validate both producers independently.
8. Revoking one producer/scope does not incorrectly authorize it through another producer's approval.
9. Temporary network failure is retried without losing acknowledged/unacknowledged batch state.
10. Tests and documentation across all three repositories describe this same model.

## 10. Document authority and migration

This document is the single authoritative cross-repository technical decision. Repository-specific API references, stream matrices, operational runbooks, and implementation notes may add details, but must not contradict it.

Earlier architecture documents, ADRs, and security contracts that describe Central pulling application data, Agent Core relaying Laravel telemetry, enrollment tokens, bearer credentials, signed Activation Grants, Ed25519 signing, or complex key management are superseded. They must be treated as historical records, not as current implementation requirements.

When implementation differs from this decision, update the implementation and its tests or explicitly record a narrowly scoped, approved exception. Do not silently change this decision through an implementation detail or an old document.
