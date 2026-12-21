# NADI Agent Core — Release Notes and Installation Policy

The current installation policy is documented in [Agent Core Installation Decision](docs/INSTALLATION-AND-RELEASE-CONTRACT.md).

Agent Core is distributed as a standalone Linux service. The target customer installation command is:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

Do not run or advertise this command as available until the installer script and matching GitHub Release assets have been published and validated. A release must include Linux AMD64 and ARM64 binaries and a matching SHA-256 checksum file.

NADI Laravel Agent remains a separate Composer package:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel installer installs only the Laravel application producer; it does not install or require Agent Core. Each producer registers and sends its own telemetry directly to Central and waits for its own administrator approval.

Older release-candidate notes, manual simpiav2 installation procedures, signed Activation Grant instructions, and provisioning-helper bootstrap instructions are historical and are not the current release contract.
