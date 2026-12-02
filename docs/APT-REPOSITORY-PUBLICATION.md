# NADI APT Repository Publication

Status: publisher implementation is prepared for review. It does not create a Cloudflare account, bucket, DNS record, archive signing key, GitHub environment, or repository credentials. Publication remains disabled until the infrastructure owner provisions and validates those items.

## Public endpoint

The intended public APT base URL is:

`https://packages.nadi.pesantrenalirsyad.org/apt`

The repository channels are:

- RC: `https://packages.nadi.pesantrenalirsyad.org/apt/dists/rc`
- Stable: `https://packages.nadi.pesantrenalirsyad.org/apt/dists/stable`

The Cloudflare R2 bucket is private to the publishing workflow. A public custom domain exposes read-only package and metadata objects; bucket write credentials are never installed on customer hosts.

## Trust anchors

Two independent trust anchors are required:

1. The existing NADI Ed25519 release key verifies the detached signature on each immutable helper `.deb` release asset and is already pinned by the Agent verifier.
2. A separately generated OpenPGP archive key signs APT `InRelease` metadata. Its public key is provisioned to customer hosts through the trusted host-management channel as `/usr/share/keyrings/nadi-archive-keyring.gpg`.

Do not reuse the Ed25519 manifest/release key as the APT OpenPGP key. Do not store either private key in the repository.

## Repository layout

```text
apt/
├── dists/
│   ├── rc/
│   │   └── main/
│   │       ├── binary-amd64/
│   │       └── binary-arm64/
│   └── stable/
│       └── main/
│           ├── binary-amd64/
│           └── binary-arm64/
└── pool/
    └── main/
        └── n/
            └── nadi-provision-helper/
```

Each channel index contains every published helper package version in that channel. The workflow enumerates the existing non-draft GitHub Releases for the selected channel and downloads both architecture packages and detached signatures. This preserves exact older versions needed when a signed Central manifest selects an older Agent release.

Package objects are immutable. On publication, an existing object is accepted only when its stored SHA-256 metadata matches the local package bytes; otherwise publication stops. A new publication adds missing immutable package objects, then uploads by-hash indexes, channel indexes, detached `Release.gpg`, and finally `InRelease`. Previously published package versions are never deleted by this workflow.

## GitHub Actions environment

Create a protected GitHub Actions environment named `nadi-package-publishing`. Restrict deployment to authorized maintainers and require approval according to the repository's release policy.

Required environment variables:

| Name | Value |
|---|---|
| `R2_ACCOUNT_ID` | Cloudflare account ID |
| `R2_BUCKET` | Dedicated private R2 bucket name |
| `NADI_APT_SIGNING_FINGERPRINT` | Full fingerprint of the dedicated OpenPGP archive signing key |

Required environment secrets:

| Name | Value |
|---|---|
| `R2_ACCESS_KEY_ID` | R2 S3-compatible access key with write access only to this bucket |
| `R2_SECRET_ACCESS_KEY` | Matching R2 secret |
| `NADI_APT_SIGNING_PRIVATE_KEY_B64` | Base64-encoded ASCII-armored OpenPGP private key |

The R2 access key must be scoped to the dedicated bucket. Do not use a Cloudflare Global API token. Do not paste secrets into chat, workflow files, repository variables, or commits.

## Manual publication

The workflow `.github/workflows/publish-apt-repository.yml` is deliberately manual and uses the protected environment. It accepts an existing GitHub Release tag and a channel:

- RC accepts a prerelease tag and requires the GitHub release to be marked as a prerelease.
- Stable accepts a final version tag and rejects a GitHub prerelease.

Before publication, the workflow:

1. Confirms the selected release exists and belongs to the requested channel.
2. Enumerates up to 1,000 non-draft GitHub Releases in that channel and downloads both architecture packages and detached signatures for each.
3. Verifies each package signature against the pinned NADI release public key.
4. Validates package identity, version, architecture, contents, ownership/mode metadata, absence of dependencies, and absence of maintainer scripts.
5. Imports the dedicated OpenPGP archive key into an isolated temporary GPG home and verifies its configured fingerprint.
6. Generates architecture-specific APT indexes, by-hash index objects, `Release`, detached `Release.gpg`, and signed `InRelease`.
7. Uploads immutable package objects and indexes before publishing the signed channel metadata to R2.

The workflow does not automatically publish when a GitHub Release is created. This prevents an accidental release event or tag push from publishing packages without an explicit maintainer action.

## Host-side source configuration

The trusted infrastructure bootstrap must provision exactly one source entry for the NADI channel, using the dedicated archive keyring. For RC:

```text
deb [arch=amd64,arm64 signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://packages.nadi.pesantrenalirsyad.org/apt rc main
```

For stable, use `stable` instead of `rc`. The source file remains root-owned and is not created or edited by Composer or Artisan.

## Release gates

Do not enable the publishing environment or distribute the host-side source until all of the following are complete:

- Cloudflare R2 bucket and public custom domain are created and HTTPS is validated.
- The bucket contains no write credentials or private key material.
- The dedicated OpenPGP archive key is generated, fingerprint-verified, backed up, and its public key is provisioned through infrastructure.
- The protected GitHub environment and bucket-scoped R2 credentials are configured.
- The generated repository is independently checked with `apt-get update` and `apt-get download nadi-provision-helper=<version>` on disposable Ubuntu hosts for both architectures.
- The root bootstrap's isolated APT configuration successfully verifies the published `InRelease` and exact package hash.
- The full non-root Composer/Artisan installation passes on clean supported hosts.

No live publication, DNS mutation, bucket creation, secret configuration, host provisioning, or production deployment is performed by this change.
