# Storage and retention

## Storage roots

Download and upload modes use separate roots:

```text
<download-root>/shares/<token>/
<upload-root>/shares/<token>/
```

Each share directory contains:

```text
<token>/
  .lock
  meta.json
  objects/
    <object-id>/
      blob                 # download object
      <sanitized-name>     # uploaded object
```

Download and upload roots must be different in production. The CLI defaults keep them separate, and each server mode should be configured with its own root.

## Metadata

`meta.json` records:

- schema version and mode
- capability token
- creation and expiration timestamps
- optional revocation timestamp
- upload limits
- file object IDs, display names, sizes, and modification times

Metadata is written with a temporary file, synchronized, and atomically renamed.

## Expiration and revocation

Expiration and revocation disable HTTP access immediately:

- expired or revoked links return 404
- committed files remain on disk
- local management commands continue to work
- the janitor never deletes committed shares

Revoke a link when it should no longer be used:

```bash
share-download revoke <token>
share-upload revoke <token>
```

## Retrieving uploads

Print the local share directory:

```bash
share-upload path <token>
```

The command remains usable for expired and revoked shares so files can be retrieved with normal filesystem or SSH tools.

## Purging

Purge is deliberately explicit and dry-run by default:

```bash
share-upload purge-expired
share-upload purge-expired --include-revoked
share-upload purge-expired --include-revoked --apply
```

Without `--apply`, no data is deleted. With `--apply`, eligible expired shares are permanently removed. Add `--include-revoked` to include revoked shares.

Use `list` before purging and include both storage roots in routine backups.

## Temporary cleanup

The server removes only:

- stale `objects/.tmp-*` upload directories
- incomplete share directories without `meta.json` after a grace period

Cleanup takes the per-share lock and never removes committed shares. It can also be invoked manually:

```bash
fileshare cleanup --root /path/to/data
```

## Backup guidance

Back up both data roots while preserving:

- directory ownership and permissions
- `meta.json`
- object directories
- lock files if taking a live backup

For a consistent backup, stop the service or snapshot the filesystem. Treat backups as sensitive: they contain the capability tokens and shared file contents.
