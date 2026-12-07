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
  objects/                  # legacy payloads and download blobs
    <object-id>/
      blob                 # download object
      <sanitized-name>     # legacy uploaded object
  files/                    # version 2 upload batch trees
    .tmp-<staging-id>/      # in-progress upload
    <batch-id>/
      <relative-path>
      nested/
        file.bin
```

Version 2 uploads preserve safe relative paths from the browser. Each multipart POST is committed as one batch directory, so a folder upload remains grouped instead of creating one opaque directory per file. Multiple POSTs create separate batches and may reuse the same relative paths without overwriting one another. Empty directories and original client modification times are not represented by browser multipart uploads.

Download and upload roots must be different in production. The CLI defaults keep them separate, and each server mode should be configured with its own root.

## Metadata

`meta.json` records:

- schema version and mode
- capability token
- creation and expiration timestamps
- optional revocation timestamp
- upload limits
- file object or batch IDs, names or relative paths, sizes, and modification times

Version 1 metadata remains readable. Version 2 is used for upload shares with batch trees; older binaries reject version 2 rather than silently rewriting it. A version 1 upload share upgrades only after its first successful version 2 upload.

Product release versions and storage schema versions are independent. A product version bump does not change the metadata schema, and a schema change must document its own compatibility and rollback requirements.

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

Print the local share directory and list retained payloads:

```bash
share-upload path <token>
share-upload files <token>
```

`files` prints whether each payload is a legacy object or a version 2 batch, its path relative to the share directory, and its size. Both commands remain usable for expired and revoked shares so files can be retrieved with normal filesystem or SSH tools.

Legacy uploads contain only sanitized basenames. Their original folder hierarchy was never recorded and cannot be reconstructed. To re-share a version 2 batch with the normal download flow, pass its `files/<batch-id>` directory to `share-download`.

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

- stale `objects/.tmp-*` legacy upload directories
- stale `files/.tmp-*` staging trees
- unreferenced `files/<batch-id>/` directories older than the cleanup grace period
- incomplete share directories without `meta.json` after a grace period

Cleanup takes the per-share lock, treats metadata as authoritative, and never removes referenced batches or committed shares. If metadata cannot be loaded, destructive batch cleanup is skipped. It can also be invoked manually:

```bash
fileshare cleanup --root /path/to/data
```

## Backup guidance

Back up both data roots while preserving:

- directory ownership and permissions
- `meta.json`
- legacy object directories
- version 2 batch trees
- lock files if taking a live backup

For a consistent backup, stop the service or snapshot the filesystem. Treat backups as sensitive: they contain the capability tokens and shared file contents.
