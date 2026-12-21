# Legacy simpiav2 Installation Notes — Deprecated

This file is retained only as a historical record of the former host-specific binary/state installation procedure. Do not run the commands below or use its legacy Activation Grant, credential, key, or state-file instructions.

Current Agent Core installation policy: [Agent Core Installation Decision](docs/INSTALLATION-AND-RELEASE-CONTRACT.md).

The approved target customer command is:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

This command is not yet supported for execution. It becomes usable only after the standalone installer, release workflow, AMD64/ARM64 release assets, and checksum verification have been implemented and validated.

NADI Laravel Agent is installed separately:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel installer must not install, update, or require Agent Core.
