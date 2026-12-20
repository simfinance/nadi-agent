# Historical Release Notes — NADI Agent v0.7.6-rc.4

This file records an earlier development candidate and is not the current release contract or installation guide. Its references to signed release digests, binary checksum verification, the legacy simpiav2 installer, Activation Gate, and older telemetry limitations are historical.

For current installation and runtime behavior, use:

- [NADI Agent README](README.md)
- [Approval-Only Runtime Contract](docs/APPROVAL-ONLY-RUNTIME-CONTRACT.md)

Current supported customer installation is Composer followed by `php artisan nadi:install`. The current Agent registers using its public `agent_instance_id`, waits for Central administrator approval, and sends operational telemetry only after Central reports approval and monitoring enabled.

The latest Central, Go Agent and Laravel Bridge CI workflows have passed. Real-host installation and approval acceptance is still required before claiming production readiness.
