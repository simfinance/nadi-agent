> **Current installation decision:** NADI Agent Core is installed independently using the standalone GitHub installer described in [Agent Core Installation Decision](../INSTALLATION-AND-RELEASE-CONTRACT.md). It is not installed by Composer or `php artisan nadi:install`. The Laravel Agent remains a separate Composer + Artisan installation and does not install Agent Core. The one-line installer is a target interface and must not be used until its script and release assets are published and verified. Historical procedures below are retained for audit/reference only.

# NADI Agent Core Functional Baseline v2.0 — Historical Scope Reference

> **Architecture authority:** [NADI Technical Decision v1.0](../NADI-TECHNICAL-DECISION-v1.0.md).
>
> This document remains a historical functional-scope reference for host-side collection. It is not an independent architecture or activation authority. Where it conflicts with the current decision, the current decision wins. In particular, Agent Core sends only its own host/server, Nginx, service, and server-log matrices directly to Central. Laravel application matrices are sent independently by NADI Laravel Agent and are not relayed by Agent Core.

## Status

The detailed host-collection scope below may be used as a capability checklist, subject to the authoritative cross-repository decision. It does not authorize extra authentication, signing, enrollment-token, bearer-credential, or key-management mechanisms.

## Functional boundary

NADI Agent Core is the host-side collector. It collects available server/OS, process/service, Nginx, network, and server-side log matrices, validates and timestamps them, buffers its own telemetry when necessary, and sends its own data directly to NADI Central.

It does not own Laravel application collection or act as a mandatory telemetry relay for NADI Laravel Agent.

## Installation and activation

The supported customer installation flow is Composer followed by `php artisan nadi:install`. Registration is pending until Central administrator approval. Agent Core sends telemetry only after its own approval and active monitoring state are reported by Central.

## Security boundary

Use HTTPS/TLS, public producer identification, Central registration/approval checks, and ordinary payload validation. Do not implement payload signing, Ed25519, signed Activation Grants, enrollment tokens, per-agent bearer credentials, or complex key lifecycle workflows.

For complete architecture, approval, data-flow, and acceptance requirements, follow [NADI Technical Decision v1.0](../NADI-TECHNICAL-DECISION-v1.0.md).
