# Releases: verification, SBOMs, versioning and support

Every Plenum release is built by the [release workflow](../.github/workflows/release.yml) from a signed tag on GitHub, with no long-lived keys. This page explains what a release contains, how to check that a download is genuine, and how versions, support and deprecations work. To install an update, see [UPGRADING.md](UPGRADING.md).

1. [What a release contains](#what-a-release-contains)
2. [Verify a download](#verify-a-download)
3. [Verify the container image](#verify-the-container-image)
4. [Rebuild it yourself (reproducible builds)](#rebuild-it-yourself-reproducible-builds)
5. [SBOMs](#sboms)
6. [Versioning](#versioning)
7. [Deprecation policy](#deprecation-policy)
8. [Support and LTS policy (proposal)](#support-and-lts-policy-proposal)
9. [Cutting a release (maintainers)](#cutting-a-release-maintainers)

## What a release contains

For a tag `vX.Y.Z` the GitHub release has these files:

| File | What it is |
|------|------------|
| `plenum_vX.Y.Z_linux_amd64`, `_linux_arm64`, `_darwin_amd64`, `_darwin_arm64`, `_windows_amd64.exe` | Static binaries (`CGO_ENABLED=0`) with the web app embedded. Built with `-trimpath`, `-buildvcs` and `-ldflags=-buildid=`, so they are reproducible. |
| `plenum_vX.Y.Z_go.spdx.json`, `plenum_vX.Y.Z_go.cdx.json` | SBOM of the Go modules linked into the binary, in SPDX 2.3 JSON and CycloneDX JSON. |
| `plenum_vX.Y.Z_web.spdx.json`, `plenum_vX.Y.Z_web.cdx.json` | SBOM of the npm packages in the web build (production dependencies from `web/package-lock.json`). |
| `plenum_vX.Y.Z_image.spdx.json` | SBOM of the container image (distroless base and the binary). |
| `SHA256SUMS` | SHA-256 of every binary and of the four source SBOMs. |
| `SHA256SUMS.sigstore.json` | Sigstore bundle: the cosign keyless signature of `SHA256SUMS`, its short-lived Fulcio certificate and the Rekor transparency log entry. |

The container image is `ghcr.io/rom/plenum:vX.Y.Z` (also tagged `X.Y.Z`, the Helm chart's default), for `linux/amd64` and `linux/arm64`. Its binary is the same file as `plenum_vX.Y.Z_linux_<arch>`: the image is built from the release binaries ([`deploy/docker/Dockerfile.release`](../deploy/docker/Dockerfile.release)), not compiled again.

In addition, GitHub stores signed attestations for the release:

* **SLSA build provenance** (`https://slsa.dev/provenance/v1`) for every binary, every SBOM and the image: which workflow, commit and runner built it.
* **SBOM attestations** (SPDX) binding the Go SBOM to the binaries; the image carries a cosign SPDX attestation.

## Verify a download

You need [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 2.4 or later and, for the attestations, the [GitHub CLI](https://cli.github.com/) 2.49 or later. Download the binary you want, `SHA256SUMS` and `SHA256SUMS.sigstore.json` into one directory.

**1. Check the signature of the checksum file.** This proves that `SHA256SUMS` was produced by this repository's release workflow for a version tag:

```sh
cosign verify-blob SHA256SUMS \
  --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/rom/Plenum/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

It prints `Verified OK`. The two values are exact for this repository:

| Flag | Value |
|------|-------|
| `--certificate-oidc-issuer` | `https://token.actions.githubusercontent.com` |
| `--certificate-identity` (one release) | `https://github.com/rom/Plenum/.github/workflows/release.yml@refs/tags/v0.7.0` |
| `--certificate-identity-regexp` (any release) | `^https://github\.com/rom/Plenum/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$` |

Pinning the exact identity of the version you downloaded is stricter than the regular expression; prefer it in automation. Do not loosen the expression to `.*`: anything else signed by any GitHub workflow would then match.

**2. Check the file against the checksums:**

```sh
sha256sum --ignore-missing -c SHA256SUMS        # Linux
shasum -a 256 --ignore-missing -c SHA256SUMS    # macOS
```

```powershell
# Windows (PowerShell)
(Get-FileHash .\plenum_v0.7.0_windows_amd64.exe -Algorithm SHA256).Hash.ToLower()
Select-String plenum_v0.7.0_windows_amd64.exe SHA256SUMS
```

**3. (Optional) Check the build provenance** with the GitHub CLI. This shows the commit and workflow run that built the file:

```sh
gh attestation verify plenum_v0.7.0_linux_amd64 \
  --repo rom/Plenum \
  --signer-workflow rom/Plenum/.github/workflows/release.yml \
  --source-ref refs/tags/v0.7.0

# The SBOM attestation of the same file:
gh attestation verify plenum_v0.7.0_linux_amd64 --repo rom/Plenum \
  --predicate-type https://spdx.dev/Document/v2.3
```

**4. Check what you run:** `plenum version` prints the version, the source commit, the build date (the commit time) and the Go toolchain; compare the commit with the tag.

```text
$ ./plenum_v0.7.0_linux_amd64 version
plenum v0.7.0
commit: 3f1c…
built:  2026-12-03T10:00:00Z
go:     go1.26.11 linux/amd64
```

`plenum version -json` prints the same as JSON.

## Verify the container image

Always deploy by digest once verified. Get the digest of a tag, then verify the cosign signature, the SBOM attestation and the SLSA provenance:

```sh
IMAGE=ghcr.io/rom/plenum
DIGEST=$(crane digest $IMAGE:v0.7.0)          # or: docker buildx imagetools inspect

cosign verify "$IMAGE@$DIGEST" \
  --certificate-identity-regexp '^https://github\.com/rom/Plenum/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

cosign verify-attestation "$IMAGE@$DIGEST" --type spdxjson \
  --certificate-identity-regexp '^https://github\.com/rom/Plenum/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  | jq -r '.payload | @base64d | fromjson | .predicate.packages[].name' | sort -u

gh attestation verify "oci://$IMAGE@$DIGEST" --repo rom/Plenum
```

In Kubernetes, enforce this at admission with the [Sigstore policy-controller](https://docs.sigstore.dev/policy-controller/overview/) or Kyverno `verifyImages`, using the same issuer and identity. Pin the digest in Helm with `image.digest` (see [KUBERNETES.md](KUBERNETES.md)).

## Rebuild it yourself (reproducible builds)

The binaries are reproducible: anyone with the same Go version (the `go` line of `go.mod`) gets byte-identical files from the tag. The build date is the commit time (`SOURCE_DATE_EPOCH`), local paths are trimmed, and the build ID is cleared.

```sh
git clone https://github.com/rom/Plenum && cd Plenum
git checkout v0.7.0
VERSION=v0.7.0 scripts/release-build.sh /tmp/rebuild linux/amd64
grep linux_amd64 /tmp/rebuild/SHA256SUMS     # compare with the published SHA256SUMS
```

The web app is embedded from the committed `web/dist` and is not rebuilt, so no npm toolchain is needed. Every release run rebuilds all binaries in a second directory with an empty cache and fails if anything differs; CI does the same for linux/amd64 on every push (`make repro-check`, [`scripts/repro-check.sh`](../scripts/repro-check.sh)).

The container image is the distroless base (pinned by the tag of that release) plus the reproducible binary, built with `SOURCE_DATE_EPOCH` set so that layer timestamps do not depend on the build time. Its binary can always be checked against `SHA256SUMS`.

## SBOMs

The SBOMs are generated by [Syft](https://github.com/anchore/syft) (pinned in the workflow):

* **Go:** read from the build information embedded in the binary, so it lists exactly the modules compiled in, with their versions, and the Go toolchain version. It does not list test-only dependencies.
* **Web:** from `web/package-lock.json`, the production npm packages bundled into `web/dist`.
* **Image:** the distroless Debian packages and the Go modules of the binary.

Inspect them with `jq`, or feed them to a scanner:

```sh
# Packages and versions
jq -r '.packages[] | "\(.name) \(.versionInfo)"' plenum_v0.7.0_go.spdx.json | sort
jq -r '.components[] | "\(.name)@\(.version) \(.purl)"' plenum_v0.7.0_web.cdx.json

# Known vulnerabilities
grype sbom:plenum_v0.7.0_go.spdx.json
osv-scanner scan --sbom plenum_v0.7.0_web.cdx.json   # or: trivy sbom plenum_v0.7.0_web.cdx.json

# Licences
jq -r '.packages[] | "\(.name): \(.licenseConcluded // .licenseDeclared)"' plenum_v0.7.0_go.spdx.json
```

For a Go binary, `go version -m plenum_v0.7.0_linux_amd64` prints the same module list straight from the file, and `govulncheck -mode binary plenum_v0.7.0_linux_amd64` checks it for reachable vulnerabilities.

The SBOMs list software packages only. The binary also embeds Plenum's own data files, which are not packages and so are not in the SBOMs: the web app, the picture library and its 200 background pictures (WebP versions, about 37.5 MB; their origin is described in [`internal/art/NOTICE.md`](../internal/art/NOTICE.md)).

### Binary and image size

The background pictures make up about half of the binary: a stripped `linux/amd64` binary is about 74 MB, of which about 35 MB are the pictures and 2.6 MB their thumbnails (it was about 36 MB before they were added). The container image grows by the same amount, since it holds only the binary on a distroless base. The 450 MB of original PNG files in `internal/art/backgrounds` are not embedded, and `.dockerignore` keeps them out of the Docker build context; `make backgrounds-check` (run in CI) checks that the embedded WebP files match them.

## Versioning

Plenum uses [Semantic Versioning 2.0](https://semver.org/) with tags `vMAJOR.MINOR.PATCH` and pre-releases such as `v0.8.0-rc.1` (published as GitHub pre-releases).

The compatibility promise covers:

* the HTTP API under `/api/v1` ([API.md](API.md)), the SCIM endpoints, and the formats of exports and of the signed audit export;
* configuration keys ([CONFIG.md](CONFIG.md)) and command-line commands and flags;
* the database schema: upgrades migrate it automatically, forward only (see [UPGRADING.md](UPGRADING.md#database-migrations));
* the cluster wire protocol between nodes of adjacent minor versions (rolling upgrades).

| Change | Before 1.0 (`0.y.z`) | From 1.0 |
|--------|----------------------|----------|
| Bug and security fixes only, no schema change | patch | patch |
| New features, new config keys, additive schema migrations, deprecations | minor | minor |
| Removing something deprecated, incompatible API or config changes, a schema change that needs downtime | minor, called out under **Breaking** in the changelog | major |

Until 1.0, a minor release may contain breaking changes, but only after a deprecation period where possible, and always listed under **Breaking** in [CHANGELOG.md](CHANGELOG.md) and in the release notes. A patch release never adds a schema migration, so a patch upgrade can always be rolled back by replacing the binary.

The UI, the HTML of pages, log message text and metric help texts are not part of the promise. Metric names and labels are, from 1.0.

## Deprecation policy

* A deprecated feature, API field, endpoint, config key or flag keeps working for **at least one minor release** (before 1.0) or **until the next major release** (from 1.0), and for at least 6 months in either case.
* Deprecations are listed under **Deprecated** in the changelog and in the docs of the item and, where practical, announced at runtime: a startup warning for a deprecated config key or flag, and `Deprecation` (RFC 9745) and `Sunset` (RFC 8594) headers on a deprecated API endpoint.
* Security fixes may remove or change behaviour without a deprecation period when there is no safe alternative; the release notes then say so.

## Support and LTS policy (proposal)

> **Status: proposal.** This is the intended policy, for discussion before 1.0. Until it is adopted, only the latest minor release is supported.

* **Current releases:** the latest minor release gets bug and security fixes as patch releases. The previous minor release gets security fixes for **3 months** after a new minor is published, so there is time to upgrade.
* **LTS releases:** from 1.0, one minor release a year is designated LTS (announced in advance, for example `1.4`). An LTS line gets security fixes and critical bug fixes for **24 months**, and only those: no new features, no schema migrations, no new config keys. Upgrades are supported from one LTS directly to the next.
* **Security fixes** are released for every supported line at the same time, with a GitHub security advisory. See [SECURITY.md](../SECURITY.md) for reporting.
* **Go and npm toolchains:** each release is built with a supported Go version. LTS lines move to newer Go patch releases, and to a new Go minor version when theirs leaves upstream support, if that does not change behaviour.
* **End of life** is announced in the release notes of the line, at least 3 months ahead.

Public-sector users who need longer support windows or backported fixes are asked to say so in the discussion of this proposal.

## Cutting a release (maintainers)

1. Update [CHANGELOG.md](CHANGELOG.md): move **Unreleased** to `## [X.Y.Z] - date`, with **Breaking**, **Deprecated** and **Upgrade notes** (schema migrations, rolling-upgrade restrictions) where they apply.
2. Set `version` and `appVersion` in `deploy/helm/plenum/Chart.yaml` to `X.Y.Z` (the workflow warns when they differ).
3. Optionally run the workflow by hand (**Actions → Release → Run workflow**): a dry run that builds everything and uploads it as a workflow artifact, but signs, pushes and publishes nothing.
4. Tag and push: `git tag -s vX.Y.Z -m "Plenum vX.Y.Z" && git push origin vX.Y.Z`. Use a pre-release suffix (`-rc.1`) for release candidates.
5. Check the run, then verify the published files as described above before announcing the release.

Repository settings that the workflow relies on: a tag protection rule (ruleset) for `v*` so only maintainers can create release tags, GitHub Packages enabled for `ghcr.io/rom/plenum`, and the image made public.
