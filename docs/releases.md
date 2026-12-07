# Releases

Releases are created automatically when a tag matching `v*` is pushed.

## Release process

1. Ensure `main` is green and all intended changes are committed.
2. Create an annotated version tag:

   ```bash
   git tag -a v0.2.0 -m "Release v0.2.0"
   git push origin v0.2.0
   ```

3. Wait for the `Release` GitHub Actions workflow to finish.
4. Verify the release contains:
   - `fileshare_<tag>_linux_amd64.tar.gz`
   - `fileshare_<tag>_linux_arm64.tar.gz`
   - `SHA256SUMS`
5. Download an archive and verify it before distributing it:

   ```bash
   VERSION=v0.2.0
   ARCH=arm64
   ASSET="fileshare_${VERSION}_linux_${ARCH}.tar.gz"
   BASE="https://github.com/Soooda/fileshare/releases/download/${VERSION}"

   curl -fLO "${BASE}/${ASSET}"
   curl -fLO "${BASE}/SHA256SUMS"
   grep -F " ${ASSET}" SHA256SUMS > "${ASSET}.sha256"
   sha256sum -c "${ASSET}.sha256"
   tar -xzf "${ASSET}"
   ```

Each archive contains the static `fileshare` binary and the AGPL-3.0 `LICENSE` file.
