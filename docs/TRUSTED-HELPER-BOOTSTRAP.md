# Historical NADI Helper Bootstrap Design — Deprecated

<badge-placeholder>

This document described an earlier APT repository, OpenPGP archive key, signed release manifest, detached signature, checksum, and infrastructure-preinstalled bootstrap design.

**It is not a current installation procedure and must not be followed.** The current Agent repository no longer contains the APT bootstrap executable, APT package, APT publication workflow, or Ansible bootstrap role.

The supported customer installation path is documented in:

- [NADI Agent README](../README.md)
- [Approval-Only Runtime Contract](APPROVAL-ONLY-RUNTIME-CONTRACT.md)

Use only:

```bash
composer require nadi/laravel-agent
php artisan nadi:install
```

The current installer downloads the release manifest and Agent artifact over HTTPS without release signatures or publisher checksums. It does not request an enrollment token, bearer credential, source-IP allowlist, or Activation Grant. The Agent registers using its public `agent_instance_id`, waits for Central administrator approval, and begins operational telemetry only after Central reports approval and monitoring enabled.

This file is retained as a historical design marker only. All commands, paths, keys, package instructions, signing requirements, and release gates from the former design are obsolete.
