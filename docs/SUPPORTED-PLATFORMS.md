# NADI Agent Core — Supported installation targets

## Supported Agent Core hosts

| Dimension | Supported baseline |
|---|---|
| Operating system | Ubuntu Linux |
| Init/service manager | systemd |
| CPU architecture | Linux AMD64 (amd64, x86_64) |
| CPU architecture | Linux ARM64 (arm64, aarch64) |
| Runtime identity | Dedicated non-root user `nadi-agent` |
| Agent count | One Agent Core per server |

The standalone installer must check the operating system, architecture, and systemd availability before making changes. Unsupported platforms must fail with a clear diagnosis before installing files or creating accounts.

## Agent Core installation

Agent Core is a standalone host service. It is not a Composer package and does not require PHP, Laravel, or Artisan.

Approved target command:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

The installer script and tagged-release workflow are now present in the repository. The command must not yet be treated as production-ready because the new workflow has not published a compatible release. Existing older release assets were built for the retired provisioning architecture and must not be used.

The new release must provide Linux AMD64 and ARM64 binaries named `nadi-agent-linux-amd64` and `nadi-agent-linux-arm64`, plus a matching `SHA256SUMS` file. The installer verifies the selected artifact checksum before installation. No detached release signature, enrollment token, bearer credential, or signing-key setup is required by the approved architecture.

## Laravel application compatibility and installation

The Laravel Agent is maintained separately in [simfinance/nadi-laravel-agent](https://github.com/simfinance/nadi-laravel-agent). Its installation remains:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

This installs and registers only the current Laravel application producer. It must not download, install, upgrade, or require Agent Core. Laravel Agent sends its own application telemetry directly to Central, independently of Agent Core.

The approved pilot compatibility baseline for Laravel Agent is Laravel 10 with PHP 8.2. Other Laravel/PHP combinations must pass compatibility tests before they are declared supported.

## Registration and approval

- Agent Core installation registers the host producer with Central using its stable public `agent_instance_id`.
- Registration begins pending.
- Central administrator approval is required before host telemetry is sent.
- Laravel application registration and approval remain independent from Agent Core approval.
- Installing either producer does not approve or activate the other producer.

## Installer behavior and boundaries

The Agent Core installer must:

- Download the matching release binary and SHA-256 checksum over HTTPS.
- Verify checksum and platform compatibility before installation.
- Create/validate the dedicated non-root `nadi-agent` account.
- Install the binary, configuration, state/spool directories, and fixed systemd unit.
- Register Agent Core with Central and report pending approval clearly.
- Be safe to rerun and preserve existing identity and pending telemetry.
- Provide documented update and uninstall procedures; uninstall preserves state/spool by default.

The installer must not modify Nginx, firewall, PHP-FPM, Supervisor, Laravel application configuration, or unrelated business services. It must not install Laravel Agent.

## Explicitly unsupported until separately approved and tested

- Windows and macOS.
- Non-Ubuntu Linux distributions.
- Linux architectures other than AMD64 and ARM64.
- Hosts without systemd.
- Automatic changes to Nginx, firewall, PHP-FPM, Supervisor, or application business configuration.

## Release readiness

A production installation release requires published AMD64/ARM64 binaries, matching SHA-256 checksums, a working installer, repeat-install/update/uninstall tests, disposable Ubuntu integration tests, pending-to-approved activation tests, retry tests, and live Agent-to-Central telemetry validation. The one-line command must not be presented as executable until these gates pass.
