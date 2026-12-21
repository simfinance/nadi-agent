> **Current installation decision:** NADI Agent Core is installed independently using the standalone GitHub installer described in [Agent Core Installation Decision](INSTALLATION-AND-RELEASE-CONTRACT.md). It is not installed by Composer or `php artisan nadi:install`. The Laravel Agent remains a separate Composer + Artisan installation and does not install Agent Core. The one-line installer is a target interface and must not be used until its script and release assets are published and verified. Historical procedures below are retained for audit/reference only.

# NADI Agent-to-Bridge Approval-State Handoff

Status: current implementation contract. This is a local approval-state handoff, not a credential broker.

## Purpose

The Go Agent receives application approval state from Central Control Poll. It publishes that state to the local Laravel Bridge through a root-owned Unix-socket broker. The Bridge remains inactive when the application is pending, rejected, suspended, revoked, stale, or mismatched.

The broker does not issue or transfer an application credential, bearer token, enrollment token, signed Activation Grant, or cryptographic proof.

## Runtime boundary

- Broker socket: `/run/nadi/credential-handoff.sock`.
- Mapping file: `/etc/nadi/bridge-mappings.json`, owned by `root:root`, mode `0600`.
- Broker service: `nadi-handoff-broker.service`, runs as root.
- Agent service: `nadi-agent.service`, runs as the dedicated non-root `nadi-agent` account.
- Broker accepts only local Unix-domain socket connections and verifies the peer UID with Linux `SO_PEERCRED`.
- The socket is owned by `root:<nadi-agent-primary-group>`, mode `0660`.
- The socket directory is `root:root`, mode `0711`.

The historical socket name contains the word `credential`; it does not indicate that credentials are transferred.

## Mapping configuration

The root-owned JSON mapping uses schema version 1:

```json
{
    "schema_version": 1,
    "agent_uid": 1001,
    "agent_gid": 1001,
    "applications": [
        {
            "application_id": "00000000-0000-4000-8000-000000000001",
            "application_key": "stable-application-identity-key",
            "base_path": "/srv/www/example",
            "runtime_uid": 33,
            "runtime_gid": 33,
            "activation_state_file": "/run/nadi/bridge-state/00000000-0000-4000-8000-000000000001.json"
        }
    ]
}
```

The helper creates this mapping from the Laravel application inventory and the actual PHP-FPM pool identities. Runtime UID/GID values are not assumed from a generic `www-data` default. Applications enrolled to one Agent must use distinct non-root PHP-FPM runtime UID/GID pairs.

The mapping file is bounded, root-owned, non-symlink, and validated with strict JSON decoding. It contains application identity and fixed paths only; it has no credential file path or source-IP allowlist.

## Broker operation

The broker supports only `publish_activation_state`: write the current Agent-derived approval state to the registered application's exact activation-state path.

It does not support `publish_application_credential` or any other credential operation.

The broker validates the kernel-reported peer UID, fixed application mapping, application ID/key pair, schema, allowed state values, bounded capability names, timestamp window, and monotonically increasing observation time. The caller cannot supply a destination path.

State files are written atomically under `/run/nadi/bridge-state/<application-id>.json`. The directory is root-owned mode `0711`. Each state file is root-owned, group-readable by the registered Laravel runtime group, and mode `0640`. The Laravel runtime cannot write or replace the assertion.

## State assertion

Protocol version 1 contains `protocol_version`, `application_id`, `application_key`, `activation_state`, `monitoring_enabled`, `capabilities`, `observed_at`, and `valid_until`.

The Agent publishes an inactive state before approval. Central starts the Agent with status `pending`; approval of the first application changes the Agent status to `approved`. After Control Poll reports Agent status approved plus application registration approved, activation active, monitoring active, and `monitoring_enabled=true`, the Agent publishes `activation_state=active` and `monitoring_enabled=true`.

The assertion lifetime is at most five minutes. A missing, malformed, stale, expired, or identity-mismatched state denies Bridge access. There is no signature or grant acknowledgement field.

## Capability behavior

Central currently approves each application as a whole. Control Poll returns approval/activation/monitoring state and the global log-ingestion setting; it does not return a per-capability administrator selection.

After approval, the Agent publishes this release's fixed standard capability set: `server_metrics`, `application_metrics`, `database_monitoring`, `queue_monitoring`, `scheduler_monitoring`, `system_logs`, and `application_logs`.

The Bridge maps these capability names to its own endpoints. `application_metrics` authorizes health, metrics, information, and the events summary endpoint; the database, queue, scheduler, and application-log capabilities authorize their respective endpoints. `server_metrics` and `system_logs` do not authorize a Laravel Bridge endpoint.

Granular per-capability administrator selection is not part of the current contract.

## Authorization and data flow

- Enrollment, Control Poll, and telemetry are Agent-initiated outbound HTTPS requests.
- The Bridge package-enabled check is not bearer authentication.
- Bridge endpoint access is checked against the local approval-state assertion and exact endpoint capability mapping.
- No Authorization header, application credential file, source-IP allowlist, Activation Grant, or release signature is used by this flow.
- The Central administrator's login remains separately authenticated.

## Operational verification

CI covers broker validation, local handoff, Bridge state reading, and endpoint capability mapping. Production-host validation must still confirm broker and Agent services start correctly, the mapping is root-owned, each Bridge sees only its own state file, pending applications remain blocked, and approved applications become reachable after the next Control Poll.
