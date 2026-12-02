# NADI APT Repository Publication

Status: publisher implementation is prepared for review. It does not register a domain, create an object-storage account or bucket, generate an archive signing key, configure DNS, or provision customer hosts. Publication remains disabled until the NADI-owned infrastructure is provisioned and validated.

## NADI-owned distribution infrastructure

NADI must own and control the complete distribution identity:

- A dedicated domain registered in an account controlled by the NADI project owner.
- DNS hosted in an account controlled by the NADI project owner, independent of the pesantrenalirsyad.org infrastructure team.
- An object-storage account and private bucket controlled by the NADI project owner.
- A public HTTPS distribution endpoint, for example `https://packages.<NADI-owned-domain>/apt`.
- The dedicated APT OpenPGP archive signing key and its protected backup.
- The GitHub Actions publishing environment and narrowly scoped object-storage credentials.

Do not use `pesantrenalirsyad.org`, its subdomains, its DNS zone, or its Cloudflare account. Do not assume Cloudflare is the DNS or storage provider.

The publisher uses the S3-compatible API so the storage backend can be selected independently. Configure the endpoint for the chosen provider. For AWS S3, use the regional S3 endpoint and region; for another S3-compatible service, use that service's HTTPS endpoint. The public HTTPS hostname may be served by the provider's CDN or a separately controlled reverse proxy. The DNS record and TLS certificate must be managed by NADI.

## Public APT endpoints

The intended repository layout is:

- RC: `https://packages.<NADI-owned-domain>/apt/dists/rc`
- Stable: `https://packages.<NADI-owned-domain>/apt/dists/stable`

The bucket remains private for writes. Public clients receive read-only access through the distribution endpoint. Bucket write credentials and private signing keys are never installed on customer hosts.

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

Each channel index contains every published helper package version in that channel. The workflow enumerates existing non-draft GitHub Releases for the selected channel and downloads both architecture packages and detached signatures. This preserves exact older versions needed when a signed Central manifest selects an older Agent release.

Package objects are immutable. On publication, an existing object is accepted only when its stored SHA-256 metadata matches the local package bytes; otherwise publication stops. A new publication adds missing immutable package objects, then uploads by-hash indexes, channel indexes, detached `Release.gpg`, and finally `InRelease`. Previously published package versions are never deleted by this workflow.

## GitHub Actions environment

Create a protected GitHub Actions environment named `nadi-package-publishing`. Restrict deployment to authorized maintainers and require approval according to the project's release policy.

Required environment variables:

| Name | Value |
|---|---|
| `NADI_APT_S3_ENDPOINT` | HTTPS endpoint of the chosen S3-compatible storage service |
| `NADI_APT_S3_BUCKET` | Dedicated private bucket name |
| `NADI_APT_S3_REGION` | Provider region; use the provider-documented value |
| `NADI_APT_SIGNING_FINGERPRINT` | Full fingerprint of the dedicated OpenPGP archive signing key |

Required environment secrets:

| Name | Value |
|---|---|
| `NADI_APT_S3_ACCESS_KEY_ID` | Storage access key scoped only to the dedicated bucket |
| `NADI_APT_S3_SECRET_ACCESS_KEY` | Matching storage secret |
| `NADI_APT_SIGNING_PRIVATE_KEY_B64` | Base64-encoded ASCII-armored OpenPGP private key |

Do not use account-wide administrative API tokens. Do not paste secrets into chat, workflow files, repository variables, or commits.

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
7. Uploads immutable package objects and indexes before publishing the signed channel metadata to the storage bucket.

The workflow does not automatically publish when a GitHub Release is created. This prevents an accidental release event or tag push from publishing packages without an explicit maintainer action.

## Host-side source configuration

The trusted infrastructure bootstrap must provision exactly one source entry for the NADI channel, using the dedicated archive keyring. Replace the placeholder hostname with the actual NADI-owned package domain after registration.

For RC:

```text
deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://packages.<NADI-owned-domain>/apt rc main
```

For stable, use `stable` instead of `rc`. The source file remains root-owned and is not created or edited by Composer or Artisan.

## Release gates

Do not enable the publishing environment or distribute the host-side source until all of the following are complete:

- NADI registers and controls its own distribution domain; DNS and registrar access are held by the project owner, not the pesantrenalirsyad.org infrastructure team.
- NADI creates and controls the object-storage account and dedicated private bucket.
- The public package hostname resolves to the selected storage/CDN origin over HTTPS with a valid certificate.
- The dedicated OpenPGP archive key is generated, fingerprint-verified, backed up, and its public key is provisioned through infrastructure.
- The protected GitHub environment and bucket-scoped storage credentials are configured.
- The generated repository is independently checked with `apt-get update` and `apt-get download nadi-provision-helper=<version>` on disposable Ubuntu hosts for both architectures.
- The root bootstrap's isolated APT configuration successfully verifies the published `InRelease` and exact package hash.
- The full non-root Composer/Artisan installation passes on clean supported hosts.

No domain registration, DNS mutation, bucket creation, secret configuration, host provisioning, live publication, or production deployment is performed by this change.
