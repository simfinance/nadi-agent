# NADI APT Repository Publication

Status: GitHub Pages publisher implementation is prepared. It does not enable GitHub Pages in repository settings, configure the protected signing environment, generate an archive signing key, provision customer hosts, or publish a live repository. Publication remains disabled until the GitHub Pages and signing prerequisites are configured and validated.

## Distribution architecture

NADI uses GitHub only for the current Agent distribution path:

- GitHub Releases stores the signed Agent binaries, helper Debian packages, and detached Ed25519 package signatures.
- GitHub Actions verifies every helper package, generates the APT indexes, and signs repository metadata.
- GitHub Pages serves the generated static APT repository over HTTPS.

The intended public repository base URL is:

`https://simfinance.github.io/nadi-agent/apt`

APT channel endpoints:

- RC: `https://simfinance.github.io/nadi-agent/apt/dists/rc`
- Stable: `https://simfinance.github.io/nadi-agent/apt/dists/stable`

No separate domain, DNS provider, object-storage account, CDN, Cloudflare account, or S3-compatible credentials are required. GitHub remains the distribution dependency by deliberate project decision; this is the simplest supported arrangement for the current scale.

## Trust anchors

Two independent trust anchors remain required:

1. The existing NADI Ed25519 release key verifies the detached signature on each immutable helper `.deb` release asset and is already pinned by the Agent verifier.
2. A separately generated OpenPGP archive key signs APT `InRelease` metadata. Its public key is provisioned to customer hosts through the trusted host-management channel as `/usr/share/keyrings/nadi-archive-keyring.gpg`.

Do not reuse the Ed25519 manifest/release key as the APT OpenPGP key. Do not store either private key in the repository.

The OpenPGP private key is used only by the protected GitHub Actions environment. The public key is distributed to hosts through the existing trusted infrastructure process; it is not fetched from the Pages site as a trust-on-first-use key.

## Repository layout

The published GitHub Pages artifact contains:

```text
/
├── index.html
├── .nojekyll
└── apt/
    ├── dists/
    │   ├── rc/
    │   │   ├── InRelease
    │   │   ├── Release
    │   │   ├── Release.gpg
    │   │   └── main/
    │   │       ├── binary-amd64/
    │   │       └── binary-arm64/
    │   └── stable/
    │       ├── InRelease
    │       ├── Release
    │       ├── Release.gpg
    │       └── main/
    │           ├── binary-amd64/
    │           └── binary-arm64/
    └── pool/
        └── main/
            └── n/
                └── nadi-provision-helper/
```

Each channel index contains every published helper package version in that channel. The workflow enumerates existing non-draft GitHub Releases for both channels and includes releases that carry the complete signed helper package set for AMD64 and ARM64. Older releases with no helper package assets are skipped; a partial package set is rejected, and the selected release must contain all four package/signature assets. Both channels are generated and deployed together so publishing an RC release cannot accidentally remove the stable repository, or vice versa.

Package objects are immutable within the generated repository. The build validates each package signature, identity, version, architecture, contents, ownership/mode metadata, absence of dependencies, and absence of maintainer scripts before generating indexes. Previously published package versions remain available as long as their GitHub Release assets remain available.

## GitHub repository configuration

Configure GitHub Pages once in the `simfinance/nadi-agent` repository:

1. Open repository Settings.
2. Open Pages.
3. Set Build and deployment source to **GitHub Actions**.
4. Save the setting.

The publishing workflow deploys the generated artifact using `actions/upload-pages-artifact` and `actions/deploy-pages`. The Pages deployment environment is named `github-pages`.

GitHub requires a `workflow_dispatch` workflow to exist on the repository's default branch before it can be manually dispatched. When this release-candidate change is promoted to the default branch, the workflow becomes manually dispatchable; select `release-candidate/agent-v0.7.6-rc1` as the run ref when publishing this RC so the matching build scripts and release metadata are used.

Create a protected GitHub Actions environment named `nadi-package-publishing`. Restrict deployment to authorized maintainers and require approval according to the project's release policy.

Required environment variable:

| Name | Value |
|---|---|
| `NADI_APT_SIGNING_FINGERPRINT` | Full fingerprint of the dedicated OpenPGP archive signing key |

Required environment secret:

| Name | Value |
|---|---|
| `NADI_APT_SIGNING_PRIVATE_KEY_B64` | Base64-encoded ASCII-armored OpenPGP private key |

Do not store the private key in repository files, workflow YAML, ordinary repository variables, commits, or customer hosts. Do not paste secrets into chat.

## Manual publication

The workflow `.github/workflows/publish-apt-repository.yml` is deliberately manual and uses the protected `nadi-package-publishing` environment. It accepts an existing GitHub Release tag and its channel:

- RC accepts a prerelease tag and requires the GitHub release to be marked as a prerelease.
- Stable accepts a final version tag and rejects a GitHub prerelease.

A single workflow run rebuilds both channels from all non-draft releases and deploys them together. This prevents one channel's deployment from replacing or deleting the other channel's content.

Before deployment, the workflow:

1. Confirms the selected release exists and belongs to the requested channel.
2. Enumerates the available non-draft GitHub Releases and refuses to proceed if the listing reaches the API limit.
3. Downloads both architecture packages and detached signatures for every release that has the complete helper package set; skips pre-helper releases with no helper assets and rejects incomplete asset sets.
4. Verifies each package signature against the pinned NADI release public key.
5. Validates package identity, version, architecture, contents, ownership/mode metadata, absence of dependencies, and absence of maintainer scripts.
6. Imports the dedicated OpenPGP archive key into an isolated temporary GPG home and verifies its configured fingerprint.
7. Generates architecture-specific APT indexes, by-hash index objects, `Release`, detached `Release.gpg`, and signed `InRelease` for each channel.
8. Uploads the complete static site as a GitHub Pages artifact and deploys it.

The workflow does not automatically publish when a GitHub Release is created. This prevents an accidental release event or tag push from publishing packages without an explicit maintainer action.

The workflow enforces a 900 MB generated-site safety budget to remain below GitHub Pages' 1 GB site limit. GitHub Pages also has published bandwidth and usage policies; monitor actual repository size and traffic as adoption grows. If the repository outgrows these limits, reassess distribution hosting rather than silently introducing another provider.

## Host-side source configuration

The trusted infrastructure bootstrap provisions exactly one source entry for the NADI channel, using the dedicated archive keyring.

For RC:

```text
deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt rc main
```

For stable, use `stable` instead of `rc`. The source file remains root-owned and is not created or edited by Composer or Artisan.

## Release gates

Do not enable publication or distribute the host-side source until all of the following are complete:

- GitHub Pages is enabled for `simfinance/nadi-agent` with GitHub Actions as its deployment source.
- The protected `nadi-package-publishing` environment and its signing fingerprint/private-key secret are configured.
- The dedicated OpenPGP archive key is generated, fingerprint-verified, backed up, and its public key is provisioned through the trusted infrastructure channel.
- The workflow successfully publishes both channel indexes and signed metadata.
- The generated repository is independently checked with `apt-get update` and `apt-get download nadi-provision-helper=<version>` on disposable Ubuntu hosts for both architectures.
- The root bootstrap's isolated APT configuration successfully verifies the published `InRelease` and exact package hash.
- The full non-root Composer/Artisan installation passes on clean supported hosts.

No production host, Central service, customer application configuration, firewall, monitoring activation, or live publication is performed by this change.
