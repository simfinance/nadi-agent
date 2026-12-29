# NADI Agent Core — Live Central Trial Runbook

- Trial Central: `https://nadi.pesantrenalirsyad.org`
- Trial purpose: validate Agent Core-only enrollment, administrator approval, host telemetry delivery, suspend, and reactivate against the actual NADI Central deployment.
- Data classification: trial host telemetry only; do not register Laravel applications or send business/application data.
- Status: **prepared; live enrollment has not yet been performed**.

## Important release compatibility gate

The currently published latest Agent Core release is the legacy prerelease `v0.7.6-rc.4`. Its tag points to commit `ed33fbb187774892770e54fe53155c5a8ac37b97`, whose source describes the retired credential/Activation Grant and provisioning architecture. Do not install that release with the current host-only Agent Core installer.

A new release built from the current `main` source is required before installation. It must contain:

- `nadi-agent-linux-amd64`
- `nadi-agent-linux-arm64`
- `SHA256SUMS`

The installer now supports an explicit version pin through `NADI_AGENT_VERSION`. This allows a trial prerelease to be selected instead of relying on GitHub's `releases/latest` endpoint, which does not select prereleases.

Example after a compatible trial prerelease is published (replace the version with the approved tag):

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh \
    | sudo env NADI_AGENT_VERSION=vX.Y.Z-rc.1 bash
```

Do not run this example until the new compatible release and its two binaries/checksum file have been verified.

## Preflight checks

Run these read-only checks from the intended Agent Core trial host:

```bash
curl -fsS https://nadi.pesantrenalirsyad.org/api/v1/nadi/releases/manifest
curl -sS -o /dev/null -w 'Central HTTP %{http_code}\n' https://nadi.pesantrenalirsyad.org/
lsb_release -ds
uname -m
systemctl is-system-running
```

The Central release manifest currently declares version `0.7.6-rc.3`; this is stale relative to the published `v0.7.6-rc.4` prerelease and must be updated to the compatible trial release when that release is published. The manifest is a separate Central release-information endpoint; Agent Core enrollment itself uses the configured Central base URL.

The Agent Core host installer defaults to `https://nadi.pesantrenalirsyad.org`. Do not override the URL unless the trial is intentionally targeting another Central environment.

## Trial sequence

### 1. Select the host

Use a disposable Ubuntu 24.04/systemd host on AMD64 or ARM64. Prefer a dedicated trial host rather than the Central application host, so the Agent can be removed without affecting the Central service. Confirm that the host is approved for monitoring and that no unrelated Agent Core installation already exists.

### 2. Install and enroll

After a compatible prerelease has been published and verified, run the version-pinned installer command above.

Expected behavior:

- Creates the `nadi-agent` non-root service account and systemd unit.
- Persists a stable public `agent_instance_id`.
- Registers Agent Core with `core_installed=true` and no Laravel application manifest.
- Leaves the Central registration pending.
- Does not send host telemetry while pending.

### 3. Verify pending registration in Central

An administrator opens **Management → Agent Core Approval** at `/management/agent-approvals`.

Identify the trial host by hostname and `agent_instance_id`. The record should show zero Laravel applications. Approve only this Agent Core host scope.

### 4. Verify host telemetry

On the trial host:

```bash
sudo systemctl status nadi-agent --no-pager
sudo journalctl -u nadi-agent -f
```

In Central, verify that host telemetry arrives for at least:

- `server_metrics`
- `nginx_metrics`

Do not approve or register any Laravel application as part of this Agent Core trial.

### 5. Verify suspend and reactivate

- Suspend the Agent Core host scope from the Central approval page.
- Wait for the next Control Poll and confirm new host telemetry stops.
- Reactivate the same Agent Core scope.
- Confirm host telemetry resumes.

Record timestamps and the observed Central status for each transition.

### 6. Cleanup

After collecting trial results, uninstall only if the host is dedicated to this trial:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh \
    | sudo env NADI_AGENT_VERSION=vX.Y.Z-rc.1 bash -s -- --uninstall
```

Uninstall removes the systemd service and program binary while preserving `/etc/nadi`, `/var/lib/nadi`, identity, state, and telemetry spool. Preserve these data until the trial is reviewed; do not delete them manually during the test.

## Acceptance criteria

- [ ] The trial host resolves and reaches Central over HTTPS with a valid TLS certificate.
- [ ] Agent Core enrollment creates one pending Agent Core record.
- [ ] The Central approval list displays the record with zero Laravel applications.
- [ ] Host telemetry is not accepted before approval.
- [ ] Admin approval enables `server_metrics` and `nginx_metrics`.
- [ ] Suspend stops new host telemetry after the next Control Poll.
- [ ] Reactivate resumes host telemetry.
- [ ] Laravel application registrations remain untouched.
- [ ] Uninstall removes the service/binary and preserves local identity/state/spool.

## Current execution limitation

A read-only GitHub Actions preflight was added at `.github/workflows/central-preflight.yml`. Run [#52465947825](https://github.com/simfinance/nadi-agent/actions/runs/52465947825) failed because the GitHub-hosted runner timed out while opening the HTTPS connection to Central (10-second connection timeout). The development container also could not resolve the hostname. These results describe the execution environments used for this test; they do **not** establish that Central is down or unreachable from the user's network.

No SSH/remote-host execution connector is available in this session. Run the read-only preflight commands from the intended trial host itself to verify its actual DNS, routing, firewall, and TLS reachability. If the commands succeed on that host, the GitHub runner timeout can be treated as an external network-path restriction.

No live enrollment, approval, suspend, telemetry write, tag, or GitHub Release has been performed by this runbook preparation.
