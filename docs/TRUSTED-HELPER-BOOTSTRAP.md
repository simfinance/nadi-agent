# Historical NADI Trusted Helper Bootstrap Design — Superseded

This document described a former privileged helper/APT bootstrap design. It is retained for audit history only. The helper package, sudoers boundary, release-signature bootstrap, enrollment-token workflow, and Composer-triggered privileged provisioning described by the old design are not part of the approved installation decision.

Current installation policy: [Agent Core Installation Decision](INSTALLATION-AND-RELEASE-CONTRACT.md).

Agent Core is intended to be installed independently through a standalone GitHub installer:

```bash
curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo bash
```

This command is a target interface only and must not be used until `install.sh`, the release workflow, and AMD64/ARM64 assets are published and validated. The installer will verify the matching SHA-256 checksum before installation.

NADI Laravel Agent remains independent:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The Laravel package must not install, upgrade, or require Agent Core. Neither producer requires enrollment tokens, bearer credentials, signed Activation Grants, or custom payload signing.
