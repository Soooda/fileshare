# Releases

Version bumps and releases are separate steps. A completed feature bumps the product version in source and the changelog, but it does not automatically create a Git tag or GitHub Release. The source version may therefore be ahead of the latest tag; installation examples should continue to use the latest published release until a new tag is intentionally pushed.

Releases are created automatically when an annotated tag matching `v*` is pushed. The current workflow publishes the tag as-is; stricter SemVer, `main` ancestry, version-stamping, and artifact-validation checks are tracked in the [v1.0.0 roadmap](roadmap.md).

## Versioning

- During `0.x`, features bump MINOR and fixes bump PATCH. Breaking changes are allowed but must be documented.
- At `1.0.0` and later, use strict SemVer: MINOR for compatible features, PATCH for compatible fixes, and MAJOR for breaking changes.
- Update `version.go`, `CHANGELOG.md`, and affected documentation together.
- Policy and release-tooling changes may remain under `Unreleased` until the next product version bump.
- Product versions are independent of storage schema versions.

## Release process

1. Ensure `main` is green and all intended changes are committed.
2. Confirm the source version and changelog entry match the version being published.
3. Create an annotated version tag:

   ```bash
   git tag -a v0.3.0 -m "Release v0.3.0"
   git push origin v0.3.0
   ```

4. Wait for the `Release` GitHub Actions workflow to finish.
5. Verify the release contains:
   - `fileshare_<tag>_linux_amd64.tar.gz`
   - `fileshare_<tag>_linux_arm64.tar.gz`
   - `SHA256SUMS`
6. Download an archive and verify it before distributing it:

   ```bash
   VERSION=v0.3.0
   ARCH=arm64
   ASSET="fileshare_${VERSION}_linux_${ARCH}.tar.gz"
   BASE="https://github.com/Soooda/fileshare/releases/download/${VERSION}"

   curl -fLO "${BASE}/${ASSET}"
   curl -fLO "${BASE}/SHA256SUMS"
   grep -F " ${ASSET}" SHA256SUMS > "${ASSET}.sha256"
   sha256sum -c "${ASSET}.sha256"
   tar -xzf "${ASSET}"
   ```

New archives built by the current workflow contain the static `fileshare` binary, the AGPL-3.0 `LICENSE` file, and the generated `man/fileshare.1` page. Older archives may contain only the binary and license.
