# Deployment

## Install a release binary

Download the archive for the host architecture and verify it against the release checksums:

```bash
VERSION=v0.2.0
case "$(uname -m)" in
  x86_64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

ASSET="fileshare_${VERSION}_linux_${ARCH}.tar.gz"
BASE="https://github.com/Soooda/fileshare/releases/download/${VERSION}"

curl -fLO "${BASE}/${ASSET}"
curl -fLO "${BASE}/SHA256SUMS"
grep -F " ${ASSET}" SHA256SUMS > "${ASSET}.sha256"
sha256sum -c "${ASSET}.sha256"
tar -xzf "${ASSET}"
sudo install -m 0755 fileshare /usr/local/bin/fileshare
```

The release archives are static Linux binaries and include the AGPL-3.0 license. Current source builds can be verified with `fileshare version`; this command is new on `main` and will first appear in the next tagged release.

## Build from source

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o fileshare .
sudo install -m 0755 fileshare /usr/local/bin/fileshare
```

## Run the two modes

Use separate data roots and private listeners:

```bash
fileshare serve --mode download --root ./data/downloads --addr 127.0.0.1:18080
fileshare serve --mode upload --root ./data/uploads --addr 127.0.0.1:18081
```

Run each mode under a dedicated service account with write access only to its own data root. Keep both listeners private and place them behind a TLS reverse proxy.

## Reverse-proxy requirements

A production proxy must:

- use TLS for public links
- preserve the original `Host` header
- route download share paths only to the download listener
- route upload share paths only to the upload listener
- support request bodies at least as large as the configured upload quota
- avoid small request-body limits
- use timeouts appropriate for large uploads and ZIP downloads
- redact capability tokens from access logs, including redirects
- avoid caching share pages or file responses
- keep `/healthz` internal

Do not expose either application listener directly to the Internet.

## Health checks

Each server exposes `GET /healthz` and returns `ok`. Probe this endpoint from the host, a private network, or the reverse proxy.

## Permissions and storage

The service identity must be able to write to both data roots. Recommended permissions are:

```bash
sudo chown -R fileshare:fileshare ./data
sudo chmod -R 700 ./data
```

Use storage that supports `flock`, Unix permissions, and same-filesystem atomic rename. Network filesystems may not provide consistent locking semantics.

## Backups

Include both data roots in normal backups. Stop the service or snapshot the filesystem for a consistent backup. Protect backups because they contain share contents and capability tokens.

## Upgrades

1. Download and verify the new release binary.
2. Replace `/usr/local/bin/fileshare`.
3. Restart the download and upload service units.
4. Verify both `/healthz` endpoints and a known share link.

Keep the previous binary available until the upgrade has been verified.

Version 0.2 and newer can read version 1 upload metadata, but older binaries reject version 2 upload metadata. Do not roll back an upload service to an older binary after version 2 batches have been committed unless you also restore a compatible metadata/data backup.
