# Configuration

## Version and help

```bash
fileshare version
fileshare --version
fileshare --help
```

The version commands print the product version. They are available in current source builds and will first appear in the next tagged release. Help prints the command list to standard error.

## CLI precedence

Download and upload creation commands resolve configuration in this order:

1. Explicit `--root` or `--base-url` flag.
2. Mode-specific environment variable.
3. Portable default.

Global options must appear before command-specific flags, subcommands, or file operands because the Go standard flag parser stops at the first non-flag argument.

```bash
share-download --root /srv/fileshare/downloads --base-url https://download.example.com file.pdf
share-upload --root /srv/fileshare/uploads --base-url https://upload.example.com --ttl 2d
share-download --root /srv/fileshare/downloads list
```

## Environment variables

| Setting | Variable | Default |
|---|---|---|
| Download root | `FILESHARE_DOWNLOAD_ROOT` | `$XDG_DATA_HOME/fileshare/downloads` or `$HOME/.local/share/fileshare/downloads` |
| Upload root | `FILESHARE_UPLOAD_ROOT` | `$XDG_DATA_HOME/fileshare/uploads` or `$HOME/.local/share/fileshare/uploads` |
| Download base URL | `FILESHARE_DOWNLOAD_BASE_URL` | `http://localhost:8080` |
| Upload base URL | `FILESHARE_UPLOAD_BASE_URL` | `http://localhost:8080` |

`XDG_DATA_HOME` must be absolute. Empty or relative values fall back to `$HOME/.local/share`.

Base URLs must be absolute `http://` or `https://` URLs with a host and no path, query, fragment, or embedded credentials. Trailing slashes are removed.

## Download creation

```bash
share-download [--root DIR] [--base-url URL] [--ttl DURATION] \
               [--max-total-size SIZE] FILE_OR_DIR...
```

- One or more regular files or directories are required.
- Directories are collected recursively.
- Symlinks and special files are rejected.
- Relative paths inside selected directories are preserved as display names.
- Duplicate display names are disambiguated.
- Files are copied into the share store before the link is returned.

Defaults:

| Option | Default |
|---|---|
| `--ttl` | `24h` |
| `--max-total-size` | unlimited unless supplied |

## Upload creation

```bash
share-upload [--root DIR] [--base-url URL] [--ttl DURATION] \
             [--max-file-size SIZE] [--max-files COUNT] \
             [--max-total-size SIZE] [--min-free SIZE]
```

Defaults:

| Option | Default |
|---|---|
| `--ttl` | `24h` |
| `--max-file-size` | `1GiB` |
| `--max-files` | `100` |
| `--max-total-size` | `10GiB` |
| `--min-free` | `20GiB` |

`--max-file-size` cannot exceed `--max-total-size`. `--max-files` must be between 1 and 10,000. `--min-free 0` disables the free-space reserve for that link.

## Management commands

```bash
share-download list
share-upload list
share-upload path <token>
share-download revoke <token>
share-upload revoke <token>
share-download purge-expired [--include-revoked] [--apply]
share-upload purge-expired [--include-revoked] [--apply]
```

The canonical `fileshare` management commands accept `--mode download|upload` and `--root DIR`:

```bash
fileshare list --mode upload --root /srv/fileshare/uploads
fileshare path --mode upload --root /srv/fileshare/uploads <token>
fileshare revoke --mode download --root /srv/fileshare/downloads <token>
fileshare purge-expired --mode upload --root /srv/fileshare/uploads --include-revoked --apply
fileshare cleanup --root /srv/fileshare/uploads
```

`cleanup` always requires an explicit root.

## Durations

Durations use a compact syntax:

```text
30m   2h   24h   2d   1w
```

Units:

- `m`: minutes
- `h`: hours
- `d`: days
- `w`: weeks

## Sizes

Sizes accept decimal or binary units:

```text
500MiB   1GiB   5GiB
500MB    1GB    5GB
```

Use consistent units when comparing limits.
