# CLI reference

Generated from the fileshare help registry. Do not edit manually.

Current source version: `v0.3.0`.

## fileshare

**fileshare v0.3.0 - credential-free private file sharing**

Create private download links or upload-only collection pages with cryptographically random capability URLs.

### Usage

```text
fileshare <command> [options]
fileshare help <command> [<subcommand>]
fileshare --help
```

### Commands

- `fileshare serve` - Run a private download or upload service
- `fileshare download` - Create a private download share
- `fileshare upload` - Create a private upload-only share
- `fileshare list` - List local shares
- `fileshare path` - Print the local directory for a share
- `fileshare revoke` - Revoke a share while retaining its data
- `fileshare purge-expired` - Preview or permanently purge eligible shares
- `fileshare cleanup` - Remove stale temporary and incomplete upload data
- `fileshare version` - Print the product version (v0.3.0)
- `fileshare help` - Show root or command-specific help

### Examples

**Create a download share**

```sh
fileshare download ./report.pdf
```

**Create an upload-only share**

```sh
fileshare upload --ttl 2d
```

**Show nested command help**

```sh
fileshare help upload files
```

### Notes

- Share URLs are bearer secrets. Send them only to intended recipients and use HTTPS outside local development.
- Upload pages expose no listing, preview, download, deletion, or management routes.
- purge-expired is a dry run unless --apply is supplied.
- Help uses automatic terminal color. Set FILESHARE_COLOR=never to disable it or FILESHARE_COLOR=always to force it.

## fileshare serve

**Run a private download or upload service**

Start the HTTP service in the foreground. Download and upload modes must use separate data roots.

### Usage

```text
fileshare serve [--mode download|upload] --root DIR [--addr ADDR]
```

### Options

| Option | Description | Default |
|---|---|---|
| `--addr ADDR` | listen address | :8080 |
| `--mode MODE` | service mode: download or upload | download |
| `--root DIR` | data directory (required) |  |
| `-h, --help` | show this help |  |

### Examples

**Serve download shares locally**

```sh
fileshare serve --mode download --root ./data/downloads --addr 127.0.0.1:8080
```

**Serve upload shares behind a private listener**

```sh
fileshare serve --mode upload --root ./data/uploads --addr 127.0.0.1:8081
```

### Notes

- --root is required and is not resolved from the mode environment variable.
- The default listen address :8080 binds all interfaces; prefer 127.0.0.1 for local or proxied deployments.
- GET /healthz returns ok. There is no built-in TLS; use a TLS reverse proxy for non-local deployments.

## fileshare download

**Create a private download share**

Copy one or more files or directory trees into a new download share and print its capability URL.

Directories are collected recursively. Symlinks and special files are rejected.

Aliases: `share-download`

### Usage

```text
fileshare download [--root DIR] [--base-url URL] [--ttl DURATION] [--max-total-size SIZE] FILE_OR_DIR...
share-download [--root DIR] [--base-url URL] [--ttl DURATION] [--max-total-size SIZE] FILE_OR_DIR...
```

### Commands

- `fileshare download list` - List local download shares
- `fileshare download revoke` - Revoke a download share while retaining its data
- `fileshare download purge-expired` - Preview or permanently purge eligible download shares

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_DOWNLOAD_ROOT, then the portable XDG/HOME path |  |
| `--base-url URL` | public base URL; defaults to FILESHARE_DOWNLOAD_BASE_URL, then http://localhost:8080 |  |
| `--max-total-size SIZE` | maximum total size | unlimited |
| `--ttl DURATION` | share lifetime | 24h |
| `-h, --help` | show this help |  |

### Operands

- One or more regular files or directories.
- A maximum of 10,000 files may be included in one share.

### Environment

- `FILESHARE_DOWNLOAD_ROOT`
- `FILESHARE_DOWNLOAD_BASE_URL`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Share a single file**

```sh
share-download ./report.pdf
```

**Share a directory for two days**

```sh
fileshare download --ttl 2d ./photos
```

**Set an explicit root and public URL**

```sh
share-download --root ./data/downloads --base-url https://download.example.test ./report.pdf
```

### Notes

- Files are copied before the URL is returned. The URL is a bearer secret.
- TTL accepts positive Go durations such as 90m or 1h30m, or compact values such as 2d and 1w.
- Sizes accept decimal or binary units such as 500MB or 5GiB; a missing unit means bytes.
- A file named list, revoke, or purge-expired can be passed as ./list, ./revoke, or ./purge-expired.

## fileshare download list

**List local download shares**

### Usage

```text
fileshare download [--root DIR] list
share-download [--root DIR] list
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_DOWNLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_DOWNLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**List download shares**

```sh
share-download list
```

### Notes

- Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.
- States include active, expired, revoked, busy, and invalid. --base-url is not used.

## fileshare download revoke

**Revoke a download share while retaining its data**

### Usage

```text
fileshare download [--root DIR] revoke TOKEN
share-download [--root DIR] revoke TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_DOWNLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from a download URL.

### Environment

- `FILESHARE_DOWNLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Revoke a download share**

```sh
share-download revoke "$TOKEN"
```

### Notes

- Revocation disables access immediately but retains all data. Repeating it is harmless.
- --base-url is not used.

## fileshare download purge-expired

**Preview or permanently purge eligible download shares**

### Usage

```text
fileshare download [--root DIR] purge-expired [--include-revoked] [--apply]
share-download [--root DIR] purge-expired [--include-revoked] [--apply]
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_DOWNLOAD_ROOT, then the portable XDG/HOME path |  |
| `--apply` | permanently delete eligible shares | false |
| `--include-revoked` | include non-expired revoked shares | false |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_DOWNLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Preview expired download shares**

```sh
share-download purge-expired
```

**Permanently delete expired and revoked download shares**

```sh
share-download purge-expired --include-revoked --apply
```

### Notes

- Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.
- --apply permanently deletes eligible shares. --base-url is not used.

## fileshare upload

**Create a private upload-only share**

Create a collection page that accepts files but exposes no listing, preview, download, deletion, or management routes.

Aliases: `share-upload`

### Usage

```text
fileshare upload [--root DIR] [--base-url URL] [--ttl DURATION] [--max-file-size SIZE] [--max-files COUNT] [--max-total-size SIZE] [--min-free SIZE]
share-upload [--root DIR] [--base-url URL] [--ttl DURATION] [--max-file-size SIZE] [--max-files COUNT] [--max-total-size SIZE] [--min-free SIZE]
```

### Commands

- `fileshare upload list` - List local upload shares
- `fileshare upload path` - Print the local directory for an upload share
- `fileshare upload files` - List retained payloads inside an upload share
- `fileshare upload revoke` - Revoke an upload share while retaining its data
- `fileshare upload purge-expired` - Preview or permanently purge eligible upload shares

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `--base-url URL` | public base URL; defaults to FILESHARE_UPLOAD_BASE_URL, then http://localhost:8080 |  |
| `--max-file-size SIZE` | maximum size per file | 1GiB |
| `--max-files COUNT` | maximum file count | 100 |
| `--max-total-size SIZE` | maximum total size | 10GiB |
| `--min-free SIZE` | free-space reserve (0 disables) | 20GiB |
| `--ttl DURATION` | share lifetime | 24h |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `FILESHARE_UPLOAD_BASE_URL`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Create an upload-only share**

```sh
share-upload
```

**Allow larger files for two days**

```sh
share-upload --ttl 2d --max-file-size 5GiB
```

**Set an explicit root and public URL**

```sh
fileshare upload --root ./data/uploads --base-url https://upload.example.test
```

### Notes

- No positional arguments are accepted. Running without options creates an upload share.
- --max-files must be between 1 and 10,000. --max-file-size cannot exceed --max-total-size.
- Exactly --min-free 0 disables the free-space reserve for the link.
- TTL and size syntax match the download command. The printed URL is a bearer secret.

## fileshare upload list

**List local upload shares**

### Usage

```text
fileshare upload [--root DIR] list
share-upload [--root DIR] list
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**List upload shares**

```sh
share-upload list
```

### Notes

- Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.
- States include active, expired, revoked, busy, and invalid. --base-url is not used.

## fileshare upload path

**Print the local directory for an upload share**

### Usage

```text
fileshare upload [--root DIR] path TOKEN
share-upload [--root DIR] path TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from an upload URL.

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Print an upload share directory**

```sh
share-upload path "$TOKEN"
```

### Notes

- Prints the absolute share directory and works for expired or revoked shares. --base-url is not used.

## fileshare upload files

**List retained payloads inside an upload share**

### Usage

```text
fileshare upload [--root DIR] files TOKEN
share-upload [--root DIR] files TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from an upload URL.

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**List uploaded payload paths**

```sh
share-upload files "$TOKEN"
```

### Notes

- Output is TSV with KIND, PATH, and SIZE columns. KIND is batch or legacy.
- Paths are relative to the share directory. Expired and revoked shares remain listable. --base-url is not used.

## fileshare upload revoke

**Revoke an upload share while retaining its data**

### Usage

```text
fileshare upload [--root DIR] revoke TOKEN
share-upload [--root DIR] revoke TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from an upload URL.

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Revoke an upload share**

```sh
share-upload revoke "$TOKEN"
```

### Notes

- Revocation disables access immediately but retains all data. Repeating it is harmless.
- --base-url is not used.

## fileshare upload purge-expired

**Preview or permanently purge eligible upload shares**

### Usage

```text
fileshare upload [--root DIR] purge-expired [--include-revoked] [--apply]
share-upload [--root DIR] purge-expired [--include-revoked] [--apply]
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory; defaults to FILESHARE_UPLOAD_ROOT, then the portable XDG/HOME path |  |
| `--apply` | permanently delete eligible shares | false |
| `--include-revoked` | include non-expired revoked shares | false |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Preview expired upload shares**

```sh
share-upload purge-expired
```

**Permanently delete expired and revoked upload shares**

```sh
share-upload purge-expired --include-revoked --apply
```

### Notes

- Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.
- --apply permanently deletes eligible shares. --base-url is not used.

## fileshare list

**List local shares**

### Usage

```text
fileshare list [--mode download|upload] [--root DIR]
```

### Options

| Option | Description | Default |
|---|---|---|
| `--mode MODE` | share mode: download or upload | download |
| `--root DIR` | data directory (defaults to the mode environment or portable path) |  |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**List upload shares**

```sh
fileshare list --mode upload --root ./data/uploads
```

### Notes

- Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.
- Wrapper equivalents are share-download list and share-upload list.

## fileshare path

**Print the local directory for a share**

### Usage

```text
fileshare path [--mode download|upload] [--root DIR] TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--mode MODE` | share mode: download or upload | upload |
| `--root DIR` | data directory (defaults to the mode environment or portable path) |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from a share URL.

### Environment

- `FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Print an upload share directory**

```sh
fileshare path --mode upload "$TOKEN"
```

### Notes

- Prints the absolute share directory and works for expired or revoked shares.
- The upload-only wrapper equivalent is share-upload path TOKEN.

## fileshare revoke

**Revoke a share while retaining its data**

### Usage

```text
fileshare revoke [--mode download|upload] [--root DIR] TOKEN
```

### Options

| Option | Description | Default |
|---|---|---|
| `--mode MODE` | share mode: download or upload | upload |
| `--root DIR` | data directory (defaults to the mode environment or portable path) |  |
| `-h, --help` | show this help |  |

### Operands

- TOKEN is the 43-character capability token from a share URL.

### Environment

- `FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Revoke a download share**

```sh
fileshare revoke --mode download "$TOKEN"
```

### Notes

- Revocation disables access immediately but retains all data. Repeating it is harmless.
- Wrapper equivalents are share-download revoke TOKEN and share-upload revoke TOKEN.

## fileshare purge-expired

**Preview or permanently purge eligible shares**

### Usage

```text
fileshare purge-expired [--mode download|upload] [--root DIR] [--include-revoked] [--apply]
```

### Options

| Option | Description | Default |
|---|---|---|
| `--apply` | permanently delete eligible shares | false |
| `--include-revoked` | include non-expired revoked shares | false |
| `--mode MODE` | share mode: download or upload | upload |
| `--root DIR` | data directory (defaults to the mode environment or portable path) |  |
| `-h, --help` | show this help |  |

### Environment

- `FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT`
- `XDG_DATA_HOME or HOME for the portable default root`

### Examples

**Preview expired upload shares**

```sh
fileshare purge-expired --mode upload --include-revoked
```

**Permanently delete eligible upload shares**

```sh
fileshare purge-expired --mode upload --include-revoked --apply
```

### Notes

- Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.
- --apply permanently deletes eligible shares.
- Wrapper equivalents are share-download purge-expired and share-upload purge-expired.

## fileshare cleanup

**Remove stale temporary and incomplete upload data**

### Usage

```text
fileshare cleanup --root DIR
```

### Options

| Option | Description | Default |
|---|---|---|
| `--root DIR` | data directory (required) |  |
| `-h, --help` | show this help |  |

### Operands

- None.

### Examples

**Clean stale upload data**

```sh
fileshare cleanup --root ./data/uploads
```

### Notes

- --root is required. There is no --mode option.
- Removes stale objects/.tmp-* directories, files/.tmp-* staging trees, unreferenced batch directories, and incomplete shares after the grace period.
- Committed shares are never removed.

## fileshare version

**Print the product version (v0.3.0)**

### Usage

```text
fileshare version
fileshare --version
```

### Options

| Option | Description | Default |
|---|---|---|
| `-h, --help` | show this help |  |

### Examples

**Show the version**

```sh
fileshare version
```

### Notes

- Prints fileshare followed by the product version. Extra arguments are rejected.

## fileshare help

**Show root or command-specific help**

### Usage

```text
fileshare help [COMMAND [SUBCOMMAND]]
fileshare --help
fileshare -h
```

### Options

| Option | Description | Default |
|---|---|---|
| `-h, --help` | show this help |  |

### Operands

- Optional command and subcommand names.

### Examples

**Show root help**

```sh
fileshare help
```

**Show upload creation help**

```sh
fileshare help upload
```

**Show nested upload file-listing help**

```sh
fileshare help upload files
```

### Notes

- Explicit help is written to standard output. Unknown topics and extra topics are errors.
- Use -- before a filename that would otherwise be interpreted as a help flag.
