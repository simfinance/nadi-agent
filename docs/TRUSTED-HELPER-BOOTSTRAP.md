# Trusted Provisioning Helper Bootstrap Boundary

Status: Historical description of the infrastructure-managed bootstrap model. It is superseded for first installation by the fully Artisan-managed bootstrap contract in `nadi/laravel-agent` ADR-0005. Do not use the Ansible role or preinstalled APT source/keyring/bootstrap requirements below as customer installation prerequisites. The current release gate is publication and verification of the complete signed host-bootstrap bundle, followed by clean-VM acceptance of the two-command Composer/Artisan flow.

## Fixed executable contracts

The infrastructure-managed APT bootstrap executable is fixed at:

```text
/usr/libexec/nadi/nadi-apt-bootstrap
```

It accepts only:

```bash
nadi-apt-bootstrap --request-stdin
```

The root-owned provisioning helper is fixed at:

```text
/usr/libexec/nadi/nadi-provision
```

It accepts only:

```bash
nadi-provision --request-stdin
```

Both requests are bounded JSON documents on standard input. Neither executable accepts caller-selected command paths, package names, arbitrary package versions, service names, destination paths, users, groups, or file modes through argv.

## Historical infrastructure-managed trust model (superseded)

The application deployment user cannot install a root-owned executable by itself. Composer scripts must never cross the privileged boundary. The earlier ADR-0004 design therefore proposed provisioning the APT source, archive keyring, and bootstrap executable through trusted infrastructure. That model is superseded by the Artisan-managed first-install flow in Bridge ADR-0005: the Bridge verifies the signed release bundle, and the root-owned bootstrap installs the APT source and keyring during `php artisan nadi:install`.

The repository also includes the manual workflow `.github/workflows/publish-host-bootstrap.yml`. It builds AMD64 and ARM64 bootstrap binaries from a trusted source ref, exports the dedicated OpenPGP APT archive public keyring from the protected signing environment, creates `SHA256SUMS`, and signs that manifest with the archive key before attaching all bundle assets to an existing Agent GitHub Release. The Ansible role verifies the detached signature and signer fingerprint, checks every bundle digest, and only then installs root-owned files. The release assets are not trusted by location alone; the pinned archive-key fingerprint remains the trust anchor.

The Ansible role at `infrastructure/ansible/roles/nadi-agent-host-bootstrap` belongs to the historical infrastructure-managed approach. It is not part of the approved customer installation sequence and must not be required to satisfy the two-command installer.


- Root-owned APT source file at `/etc/apt/sources.list.d/nadi.list`.
- Dedicated OpenPGP archive keyring at `/usr/share/keyrings/nadi-archive-keyring.gpg`.
- Root-owned `nadi-apt-bootstrap` executable at `/usr/libexec/nadi/nadi-apt-bootstrap`.
- Exact sudoers authorization for the deployment account and the two fixed NADI executables.

The bootstrap binary is built from `cmd/nadi-apt-bootstrap`. It embeds the pinned raw Ed25519 NADI release-verification public key and fingerprint. The public key is the same trust anchor used to verify the signed Central Agent release manifest. A release-key rotation requires rebuilding and redeploying the bootstrap binary.

The APT archive OpenPGP key is a separate trust anchor. It must not be derived from or substituted with the raw Ed25519 manifest-signing key. APT verifies signed `InRelease` metadata and the package hashes in the signed repository index using this dedicated archive keyring.

The APT source file must contain exactly one active HTTPS binary repository entry using the dedicated `Signed-By` keyring. The bootstrap overrides APT source, preference, package-list, package-cache, and archive-cache paths so that only the NADI repository is visible during helper installation. Other host repositories cannot satisfy the helper package name.

Expected infrastructure-owned paths:

| Path | Required owner/mode | Purpose |
|---|---|---|
| `/etc/apt/sources.list.d/nadi.list` | root:root, not group/other writable | One HTTPS NADI binary repository entry |
| `/usr/share/keyrings/nadi-archive-keyring.gpg` | root:root, readable by APT, not group/other writable | Dedicated OpenPGP archive trust anchor |
| `/usr/libexec/nadi/nadi-apt-bootstrap` | root:root, 0755 | Fixed root bootstrap executable |
| `/usr/libexec/nadi/nadi-provision` | root:root, 0755 | Fixed provisioning helper installed by APT |

The bootstrap creates isolated package-list/cache directories under `/var/lib/nadi-apt-bootstrap` and `/var/cache/nadi-apt-bootstrap`. APT partial-download directories are owned by the non-root `_apt` sandbox account, group root, mode 0700. The bootstrap fails closed if the expected `_apt` account or trusted directory ownership is unavailable.

These are infrastructure trust-policy provisions, not manual Agent installation steps for the application owner. The customer-facing workflow remains Composer followed by Artisan.

## Signed helper package

The APT package is named `nadi-provision-helper`. It is architecture-specific and contains exactly one file:

- `/usr/libexec/nadi/nadi-provision`

The package must have no dependencies and no maintainer scripts, triggers, service units, configuration files, credentials, or additional executables. Package construction uses root ownership metadata and validates the source Agent binary against the SHA-256 digest in the signed Central release manifest.

The package version and architecture must match the selected Agent release. The packaged helper bytes must be identical to the selected Agent artifact. CI must reject any package with an unexpected file, owner, mode, dependency, or maintainer script.

The APT repository must publish the exact helper package version and architecture before Central offers the matching Agent release manifest. The detached Ed25519 signature previously used for standalone `.deb` release assets is not a substitute for signed APT repository metadata and is not the trust mechanism used by this bootstrap.

## Artisan-managed bootstrap sequence

1. The deployment user runs `php artisan nadi:install`; UID 0 is rejected.
2. Laravel validates the root-owned bootstrap executable and the exact non-interactive sudo authorization before downloading the Agent release.
3. Laravel fetches the signed Central release manifest, verifies it with the configured release trust anchor, selects the local architecture, downloads the Agent artifact, and verifies its SHA-256 digest.
4. Laravel passes the exact original manifest bytes and detached signature to `/usr/bin/sudo -n -- /usr/libexec/nadi/nadi-apt-bootstrap --request-stdin`.
5. The bootstrap independently verifies the manifest signature using its embedded public key and fingerprint. It derives the exact package version and architecture from the verified manifest; no caller-supplied package name, version, repository, APT option, or path is trusted.
6. The bootstrap validates the root-owned NADI APT source and dedicated archive keyring, prepares isolated APT lists/cache directories, runs APT update against only the NADI source, and installs only `nadi-provision-helper=<verified-version>` using fixed absolute APT argument vectors. It never invokes a shell or runs `apt-get` or `dpkg` directly through sudo.
7. The bootstrap refuses to downgrade an installed helper or accept an architecture mismatch. It verifies the installed package identity, exact version and architecture, helper path, root ownership, exact mode 0755, non-symlink ancestry, and the helper executable SHA-256 against the selected artifact digest in the signed manifest.
8. Laravel validates the bootstrap result envelope against the signed Agent version and local architecture, then revalidates the fixed root-owned helper path.
9. Only after successful helper bootstrap does Laravel submit the existing `install_agent` operation. The helper protocol and its three operations remain unchanged.

If the manifest signature, APT repository signature, source/keyring configuration, exact package version, package architecture, helper hash, root ownership, mode, sudo authorization, or response envelope fails, Artisan stops before Agent provisioning or enrollment. There is no fallback to direct `apt-get`, `dpkg`, a shell, a manually downloaded package, or an alternate helper path.

## One signed Agent binary for Agent and helper

The provisioning helper is a second invocation mode of the same `cmd/nadi-agent` executable verified by the signed Central release manifest.

The installer installs the verified Agent artifact at:

- `/opt/nadi/bin/nadi-agent`
- `/usr/libexec/nadi/nadi-provision`

The second file must be byte-for-byte identical to the verified artifact. The Debian helper package must be built from that same release output. The helper is not an independently trusted executable or unsigned secondary build.

The executable selects helper mode only when invoked with the `nadi-provision` basename. It validates its resolved executable path against the fixed helper path before reading or dispatching the request. Invoking the same binary under the Agent name continues to use the normal Agent CLI.

## Runtime self-validation and protocol

Before dispatching a privileged request, the helper validates its own resolved path against the fixed installation path. The validation rejects:

- an executable launched from any other path;
- a symlinked executable or symlinked parent path;
- a non-regular executable;
- an executable not owned by root;
- group/other-writable executable or parent directories;
- an executable without execute permission;
- setuid or setgid bits on the helper executable.

Protocol version 1 exposes three operation-specific request envelopes:

- `install_agent`: verify and install only; no enrollment token.
- `enroll_agent`: one complete application manifest and one-time token on standard input; enrollment runs as `nadi-agent`.
- `start_agent`: enable/start only the fixed NADI units after verifying registration and broker completion.

The helper rejects unknown fields, unknown operations, duplicate JSON keys, trailing JSON values, oversized input, and unsupported protocol versions. An uncertain enrollment result remains non-retryable until reconciled. The helper never accepts caller-selected commands, units, users, groups, filesystem destinations, or permissions.

Monitoring remains blocked until Central approval, a valid signed Activation Grant, and accepted grant acknowledgement are present.

## Deployment-user invocation and sudoers

Laravel, Composer, Artisan, service providers, and package-owned writable files must run as the application deployment user, never as root. Do not run `composer require` or `php artisan nadi:install` with sudo or from a root shell.

The deployment user first obtains host-approved sudo authorization through the interactive terminal used to run Artisan. The Laravel installer runs `sudo -v` without capturing or storing the password, then invokes only these two fixed commands non-interactively:

```text
/usr/bin/sudo -n -- /usr/libexec/nadi/nadi-apt-bootstrap --request-stdin
/usr/bin/sudo -n -- /usr/libexec/nadi/nadi-provision --request-stdin
```

A normal host account with ordinary sudo rights does not need NADI-specific sudoers entries. For restricted deployment accounts, the server administrator may instead provision exact command authorization for the two fixed invocations. Any such sudoers file must be root-owned, mode 0440, and validated with `visudo -cf`. Do not grant direct APT/dpkg execution, a wildcard, shell, arbitrary executable arguments, or a general root command through a NADI-specific sudoers rule.

The installer never reads, captures, stores, or forwards the sudo password. Interactive authorization is available only when Artisan has a complete interactive terminal; non-interactive execution requires an already-valid sudo timestamp or exact non-interactive authorization. The PHP-FPM runtime identity remains separate from the installer caller and from the `nadi-agent` service identity.

This authorization change does not provision the initial root-owned APT bootstrap executable, NADI APT source, or archive keyring. Those remain infrastructure trust prerequisites and must be deployed through a trusted host-management channel before Artisan can bootstrap the helper.

## CI and release gates

CI builds the APT bootstrap executable for Linux AMD64 and ARM64, runs unit/race tests and vet, verifies the fixed helper package contents, and includes the bootstrap binaries in the unsigned RC validation artifact. The CI artifact is for validation only; it is not a production bootstrap distribution channel.

Production release remains blocked until:

- the signed NADI APT repository is published for every supported architecture;
- the dedicated OpenPGP archive key is generated, protected, and distributed through infrastructure;
- signed `InRelease` metadata and exact-version helper packages are independently verified;
- the root-owned bootstrap executable is deployed through the trusted host-management channel;
- ordinary host-approved sudo access is verified on the deployment account, or optional restricted-account sudoers rules are deployed and validated with `visudo -cf`;
- disposable Ubuntu host tests verify APT isolation, exact-version installation, helper digest verification, root/non-root boundaries, and systemd integration;
- the complete Composer, Artisan, helper, Agent, Broker, Bridge, Central enrollment, approval, Activation Grant, and acknowledgement flow passes end-to-end.

No production host, Central service, customer application configuration, firewall, or monitoring activation is modified by package build tests.
