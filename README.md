# fileshare

`fileshare` is a small, credential-free file-sharing CLI and service written in Go using only the standard library.

It provides two isolated modes:

- **Download shares**: create an unlisted capability link for one or more files or directories.
- **Upload shares**: create a strictly upload-only collection page with no listing, preview, download, deletion, or management routes.

Each link is protected by a cryptographically random bearer token. There are no accounts, passwords, API keys, cookies, or public administration endpoints.

## Features

- Private download links for individual files, multiple files, or directory trees.
- Streaming ZIP downloads for multi-file shares.
- Upload-only recipient pages with per-file, file-count, and aggregate-size limits.
- Real-time overall upload progress, folder selection, and preserved directory trees.
- Default 24-hour expiration and 1 GiB per uploaded file.
- Expiration and revocation disable access while retaining data.
- Explicit dry-run-by-default purge commands.
- Atomic metadata writes, per-share filesystem locks, and all-or-nothing multipart uploads.
- Separate storage roots for download and upload modes.

## Requirements

`fileshare` targets Linux and other Unix-like systems that provide `flock`, `statfs`, Unix permissions, and same-filesystem atomic rename. Windows is not currently supported.

- Go 1.27 or newer to build from source.
- A TLS reverse proxy for any non-local deployment.

## Install

### From a release

Download the archive for your Linux architecture, verify it against the release checksums, and install the binary:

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

Ensure `/usr/local/bin` is on `PATH`. The current `v0.2.0` archive contains the binary and license; archives built by the updated workflow will also include `man/fileshare.1`. The `share-download` and `share-upload` wrappers are installed from source only.

### From source

```bash
go install .
install -m 0755 bin/share-download "$HOME/.local/bin/share-download"
install -m 0755 bin/share-upload "$HOME/.local/bin/share-upload"
```

Ensure `$(go env GOPATH)/bin` is on `PATH`. The wrappers invoke `fileshare` from `PATH`.

## Version

```bash
fileshare version
fileshare --version
```

Both commands print the product version. Current source builds report `v0.3.0`; the latest tagged release is `v0.2.0`. See [CHANGELOG.md](CHANGELOG.md) for release history and [docs/roadmap.md](docs/roadmap.md) for the v1.0.0 readiness checklist.

## Help and man page

```bash
fileshare --help
fileshare -h
fileshare help
fileshare help upload
fileshare help upload files
fileshare upload --help
share-upload files -h
```

Explicit help is written to standard output. Running `fileshare` without arguments keeps the historical behavior of writing root help to standard error. Help uses automatic terminal color; `NO_COLOR`, `CLICOLOR=0`, and `TERM=dumb` disable it, while `FILESHARE_COLOR=auto|always|never` selects the policy.

The complete generated reference is in [docs/cli.md](docs/cli.md). A generated man page is available in the repository and release archives:

```bash
man ./man/fileshare.1
# After installing a future archive that includes the man page:
sudo install -Dm0644 man/fileshare.1 /usr/local/share/man/man1/fileshare.1
man fileshare
```

## Create links

```bash
share-download ~/Documents/report.pdf
share-download ~/Photos/trip ~/Downloads/package.zip
share-download --ttl 7d ~/Downloads/package.zip
share-download --max-total-size 5GiB ~/Photos/trip

share-upload
share-upload --ttl 2d --max-file-size 5GiB --max-total-size 50GiB
share-upload --max-files 500 --max-total-size 100GiB
```

Creation prints the share URL. The URL is a bearer secret; send it only to the intended recipient.

Global `--root` and `--base-url` options must appear before command-specific flags, subcommands, or file operands:

```bash
share-download --root ./data/downloads --base-url https://download.example.com report.pdf
share-upload --root ./data/uploads --base-url https://upload.example.com --ttl 2d
share-download --root ./data/downloads list
```

The equivalent canonical commands are:

```bash
fileshare download [--root DIR] [--base-url URL] [options] FILE_OR_DIR...
fileshare upload [--root DIR] [--base-url URL] [options]
```

## Manage shares

```bash
share-download list
share-upload list
share-upload path <token>
share-upload files <token>
share-download revoke <token>
share-upload revoke <token>
share-download purge-expired
share-upload purge-expired --include-revoked
share-upload purge-expired --include-revoked --apply
```

- `list` shows active, expired, and revoked shares.
- `path` prints the local directory for an upload share.
- `files` lists retained upload payloads and their paths inside an upload share.
- `revoke` disables a link immediately but retains its data.
- `purge-expired` is a dry run unless `--apply` is supplied.
- `--include-revoked` also makes revoked shares eligible for purge.

## Configuration

Creation commands resolve the data root and base URL in this order:

1. Explicit `--root` or `--base-url` flag.
2. Mode-specific environment variable.
3. Portable default.

| Setting | Environment variable | Default |
|---|---|---|
| Download root | `FILESHARE_DOWNLOAD_ROOT` | `$XDG_DATA_HOME/fileshare/downloads` or `$HOME/.local/share/fileshare/downloads` |
| Upload root | `FILESHARE_UPLOAD_ROOT` | `$XDG_DATA_HOME/fileshare/uploads` or `$HOME/.local/share/fileshare/uploads` |
| Download base URL | `FILESHARE_DOWNLOAD_BASE_URL` | `http://localhost:8080` |
| Upload base URL | `FILESHARE_UPLOAD_BASE_URL` | `http://localhost:8080` |

Relative or empty `XDG_DATA_HOME` values fall back to `$HOME/.local/share`.

See [docs/configuration.md](docs/configuration.md) for all flags, defaults, and TTL/size syntax.

## Deployment

See [docs/deployment.md](docs/deployment.md) for standalone-binary deployment, permissions, health checks, reverse-proxy requirements, backups, and upgrades.

## Retention and cleanup

Expiration and revocation return HTTP 404 but do not delete files. Retrieve uploads with:

```bash
share-upload path <token>
share-upload files <token>
```

New uploads are stored under `files/<batch-id>/` with their uploaded directory structure preserved. Each upload request is a separate batch. Shares created by older versions remain in the legacy `objects/<object-id>/` layout; their original folder paths were not recorded and cannot be recovered.

Permanently delete eligible data only after reviewing the dry-run output:

```bash
share-upload purge-expired --include-revoked
share-upload purge-expired --include-revoked --apply
```

The background janitor removes only stale temporary upload directories, unreferenced upload batches, and incomplete share directories. It never deletes committed shares.

See [docs/storage-and-retention.md](docs/storage-and-retention.md) for the on-disk layout and backup guidance.

## Security model

Capability tokens are the entire authentication boundary. Use HTTPS, short expirations, trusted recipients, and redacted proxy logs. The service does not encrypt data at rest, so protect the storage filesystem and backups.

Upload pages expose no listing, preview, download, deletion, or management routes. Download shares expose only the files explicitly copied into that share.

Read [docs/security.md](docs/security.md) before deploying publicly.

## Development

```bash
gofmt -w .
go test ./...
go vet ./...
go build ./...
go test -race ./...
git diff --check
```

After changing the help registry, regenerate the checked-in CLI reference and man page:

```bash
UPDATE_CLI_DOC=1 go test ./... -run TestCLIDocumentation
```

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the direct-to-`main` workflow and versioning rules.

## License

`fileshare` is licensed under the GNU Affero General Public License, version 3.0. See [LICENSE](LICENSE).

If you modify the software and provide it to users over a network, AGPL-3.0 requires those users to be offered the corresponding source of your modified version.
