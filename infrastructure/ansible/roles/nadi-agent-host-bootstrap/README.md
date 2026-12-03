# NADI Agent trusted host bootstrap (Ansible)

This role provisions only the initial root-owned trust prerequisites required
by the Laravel Artisan installer:

- `/usr/libexec/nadi/nadi-apt-bootstrap`
- `/usr/share/keyrings/nadi-archive-keyring.gpg`
- `/etc/apt/sources.list.d/nadi.list`

It does not install the Agent, create a service, enroll an application, request
monitoring activation, or modify firewall/network policy. It does not create
NADI-specific sudoers rules. A deployment account with ordinary host-approved
sudo rights can authorize the later Artisan operation interactively.

## Publishing the bundle

Use the manual GitHub Actions workflow `.github/workflows/publish-host-bootstrap.yml`
with the existing Agent release tag (for example `v0.7.6-rc.1`) and trusted
source ref `main` or an exact commit SHA. The workflow publishes these
additional, uniquely named release assets without replacing the Agent
`BUILD-INFO.txt` or `SHA256SUMS` assets:

- `nadi-apt-bootstrap-linux-amd64`
- `nadi-apt-bootstrap-linux-arm64`
- `nadi-archive-keyring.gpg`
- `nadi-host-bootstrap-SHA256SUMS`
- `nadi-host-bootstrap-SHA256SUMS.asc`
- `nadi-host-bootstrap-BUILD-INFO.txt`

The workflow signs the checksum manifest with the protected APT archive
signing key. Download the complete bundle to the Ansible controller's
artifact directory; do not place the private signing key on the controller
or target host.

## Trust boundary

Run this role only through an already trusted infrastructure-management
channel (for example, the organization's Ansible controller and inventory).
Do not download an arbitrary executable on the target and run it as root.

The controller must provide the bootstrap binary, APT archive keyring, signed
`nadi-host-bootstrap-SHA256SUMS` manifest, and detached `nadi-host-bootstrap-SHA256SUMS.asc` signature as local
regular files in one bundle directory. The checksum manifest is signed by the
dedicated OpenPGP APT archive key. Pin these trust values in protected
inventory or controller-side secret/configuration management:

- SHA-256 digest of the exact architecture-specific bootstrap binary.
- SHA-256 digest of the exact OpenPGP archive keyring.
- Full 40-character OpenPGP primary-key fingerprint for that keyring.

The role verifies the manifest signature and signer fingerprint, checks every
bundle digest, installs the bootstrap and keyring as root-owned files with
fixed modes, and verifies the installed file digests and metadata. The APT
source is generated from the fixed repository base URL and an explicit `rc`
or `stable` channel. Do not trust an unsigned checksum file downloaded beside
the binaries.

The Ed25519 release-manifest key and the OpenPGP APT archive key are separate
trust anchors. Supply the OpenPGP keyring from the trusted infrastructure
artifact store; do not fetch a keyring from the APT Pages host as trust-on-first-use.

## Required variables

| Variable | Required value |
|---|---|
| `nadi_agent_bootstrap_source` | Controller-local path to the architecture-specific `nadi-apt-bootstrap` binary |
| `nadi_agent_bootstrap_sha256` | Pinned 64-character SHA-256 digest |
| `nadi_agent_bootstrap_architecture` | `amd64` or `arm64`, matching the target |
| `nadi_agent_bootstrap_manifest_source` | Controller-local path to signed `nadi-host-bootstrap-SHA256SUMS` |
| `nadi_agent_bootstrap_manifest_signature_source` | Controller-local path to `nadi-host-bootstrap-SHA256SUMS.asc` |
| `nadi_agent_bootstrap_bundle_directory` | Controller-local directory containing all bundle artifacts |
| `nadi_agent_apt_keyring_source` | Controller-local path to the dedicated OpenPGP archive keyring |
| `nadi_agent_apt_keyring_sha256` | Pinned 64-character SHA-256 digest |
| `nadi_agent_apt_keyring_fingerprint` | Full 40-character primary-key fingerprint |
| `nadi_agent_apt_channel` | `rc` or `stable` |

The controller needs `gpg` available to inspect the supplied public keyring.
The target must be Debian or Ubuntu. The role deliberately fails closed for
unknown distributions, architectures, missing artifacts, digest mismatches,
and fingerprint mismatches.

## Example playbook

```yaml
---
- name: Provision NADI trusted Agent bootstrap
  hosts: nadi_agent_hosts
  become: true
  gather_facts: true

  roles:
    - role: nadi-agent-host-bootstrap
      vars:
        nadi_agent_bootstrap_source: "{{ playbook_dir }}/artifacts/nadi-apt-bootstrap-linux-amd64"
        nadi_agent_bootstrap_sha256: "{{ vault_nadi_bootstrap_amd64_sha256 }}"
        nadi_agent_bootstrap_architecture: "amd64"
        nadi_agent_bootstrap_manifest_source: "{{ playbook_dir }}/artifacts/nadi-host-bootstrap-SHA256SUMS"
        nadi_agent_bootstrap_manifest_signature_source: "{{ playbook_dir }}/artifacts/nadi-host-bootstrap-SHA256SUMS.asc"
        nadi_agent_bootstrap_bundle_directory: "{{ playbook_dir }}/artifacts"
        nadi_agent_apt_keyring_source: "{{ playbook_dir }}/artifacts/nadi-archive-keyring.gpg"
        nadi_agent_apt_keyring_sha256: "{{ vault_nadi_apt_keyring_sha256 }}"
        nadi_agent_apt_keyring_fingerprint: "{{ vault_nadi_apt_keyring_fingerprint }}"
        nadi_agent_apt_channel: "rc"
```

For ARM64 hosts, use the ARM64 bootstrap artifact and set the architecture to
`arm64`. Keep artifact paths and pinned digests in the same trusted release
promotion process. Never copy private signing keys to the controller role or
target hosts.

## Operational result

After this role succeeds, the application deployment user can run the
customer-facing Composer and Artisan flow. Artisan still verifies the signed
Central release manifest and invokes the fixed root-owned bootstrap/helper
commands. The role does not bypass Central approval or the Activation Grant
acknowledgement gate.
