# NADI Agent Core Installation Decision

- Status: **Approved — current customer installation policy**
- Decision date: 2026-12-21
- Applies to: NADI Agent Core distribution and installation
- Related authority: [NADI Technical Decision v1.0](NADI-TECHNICAL-DECISION-v1.0.md)

## Decision

NADI Agent Core has its own standalone installation path. It is not installed by Composer or by the Laravel Agent Artisan command.

The intended customer installation experience is one command:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

**Availability notice:** this is the approved customer interface, but it must not be advertised as production-ready until a compatible GitHub Release with both architecture binaries and `SHA256SUMS` is published and the live Central enrollment/approval/telemetry path has been validated.

NADI Laravel Agent remains a separate Laravel package:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel Agent installer installs/configures only the Laravel application producer. It must not download, install, upgrade, or require NADI Agent Core. Agent Core and Laravel Agent are independent telemetry producers and each sends its own telemetry directly to Central.

## Installer responsibilities

The Agent Core installer must:

1. Detect and validate the supported Linux distribution, systemd availability, and CPU architecture before making changes.
2. Select the matching Linux AMD64 or ARM64 artifact from a published GitHub Release.
3. Download the binary and its SHA-256 checksum over HTTPS and verify the checksum before installation.
4. Install the binary into the documented system location and create/validate a dedicated non-root `nadi-agent` runtime account.
5. Create only the directories and systemd unit required by Agent Core.
6. Configure the Central URL with the documented default and allow an explicit operator override.
7. Register Agent Core with Central using its stable public `agent_instance_id`.
8. Leave the registration pending until a Central administrator approves it.
9. Enable and start the service after successful local setup; the runtime must continue control polling while approval is pending and must not send host telemetry until Central approves the Agent Core scope.
10. Provide clear status, update, and uninstall instructions without deleting identity or telemetry data unexpectedly.

## Explicitly excluded from the installer

- Composer, PHP, Laravel, or Artisan as Agent Core installation prerequisites.
- Installing Laravel Agent or modifying any Laravel application.
- Enrollment tokens, bearer credentials, payload signing, signed Activation Grants, or complex key lifecycle setup.
- Mandatory release-signature infrastructure. SHA-256 verification of the published release asset is the approved distribution integrity check for this simple installation path.
- Automatic changes to Nginx, firewall, PHP-FPM, Supervisor, or unrelated business services.
- Treating installation or successful registration as Central approval.

## Installer operations

The repository installer supports these modes:

- Default / `--install`: fresh installation or idempotent update.
- `--update`: download and install the latest compatible stable release while preserving existing identity and spool.
- `--status`: show the systemd service status.
- `--uninstall`: stop and disable the service, remove the service unit and program binary, and preserve `/etc/nadi`, `/var/lib/nadi`, identity, state, and telemetry spool.

Examples:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash -s -- --update
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash -s -- --status
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash -s -- --uninstall
```

The systemd service runs `nadi-agent --enroll` as `ExecStartPre`. Registration is idempotent: an existing registered identity is retained, and an incomplete registration request is retried from its persisted request body when the service restarts. The service starts host monitoring only after Central approval.

For an explicitly selected release candidate, set `NADI_AGENT_VERSION` to the exact published tag (for example, `v1.2.3-rc.1`) when invoking the installer. The installer validates the version string and downloads only from that tag's release assets. When the variable is omitted, it uses GitHub's latest stable release. This explicit pin is intended for controlled trials; it must not be used to select the legacy `v0.7.6-rc.4` artifact.

### Central approval and activation

1. After installation, sign in to NADI Central as an administrator.
2. Open **Management → Agent Core Approval** (`/management/agent-approvals`).
3. Find the new server by hostname and `agent_instance_id`. An Agent Core-only registration correctly shows **0 applications**.
4. Select **Approve** for that Agent Core instance. This approves host telemetry only; it does not approve any Laravel application.
5. The running Agent Core polls Central automatically and begins host telemetry collection after the approved state is received.
6. Verify the service with `sudo systemctl status nadi-agent` and inspect delivery/control logs with `sudo journalctl -u nadi-agent -f`.
7. Use **Suspend** or **Reactivate** on the same Central page to stop or resume host telemetry. Laravel application approval remains a separate workflow.

## Current implementation status

The Agent Core runtime has been aligned to the host-only producer contract. It registers Agent Core without a Laravel application manifest, gates host telemetry on Central's Agent Core approval state, and sends only host/server telemetry. The legacy privileged provisioning helper, Laravel Bridge handoff broker, Laravel application collector, and application spool have been removed from the Agent Core runtime source tree.

The standalone `install.sh` and tagged-release workflow are implemented in source. The workflow publishes these assets for a release tag `vX.Y.Z`:

- `nadi-agent-linux-amd64`
- `nadi-agent-linux-arm64`
- `SHA256SUMS`

Automated disposable-host lifecycle validation has passed on Ubuntu 24.04 with real systemd runners for both AMD64 and ARM64. The test covers fresh installation, service startup, binary update, configuration/identity/spool preservation, simulated enrollment outage and recovery, and uninstall preservation. This uses a test binary and simulated Central responses; it is not a live Central integration test.

Central CI also verifies an Agent Core-only registration with no Laravel applications, pending-to-approved transition, acceptance of `server_metrics` and `nginx_metrics`, and rejection after suspension. The latest successful run is [Central CI #52443827493](https://github.com/simfinance/nadi-central/actions/runs/52443827493). This is Central application CI, not a production Central enrollment.

No compatible GitHub Release has yet been published. Older release assets belong to the retired provisioning architecture and are not compatible with this installer. The customer command remains unavailable for production use until a compatible release is published and the live Central enrollment/approval/telemetry path is validated.

## Release and operational requirements

- Publish separate, versioned Linux AMD64 and ARM64 binaries as GitHub Release assets using the exact names above.
- Publish a matching SHA-256 checksum file for both release assets.
- Keep the installer idempotent and fail with a clear message on unsupported systems or checksum mismatch.
- Do not overwrite an existing identity or delete the local spool during update.
- Uninstall must stop/disable the service and remove program files only when explicitly requested; preserve state/spool by default.
- Document the supported Ubuntu/systemd baseline and the exact release asset naming convention.
- Validate fresh install, repeat install, update, uninstall, pending approval, approval transition, retry, and direct Central telemetry delivery on disposable supported hosts before calling the installer production-ready.

## Decision boundaries

This document changes the Agent Core installation and distribution experience only. It does not change Central's registration/approval contract or the independent Composer + Artisan installation of NADI Laravel Agent.
