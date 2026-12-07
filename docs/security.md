# Security

## Capability URLs are bearer secrets

Every share URL contains a cryptographically random token. Anyone who obtains the URL can use the share until it expires or is revoked.

- Use HTTPS for all non-local deployments.
- Send links only to intended recipients.
- Prefer short expirations.
- Revoke links immediately if they leak.
- Do not place capability URLs in public issues, logs, analytics, or referrers.
- Remember that URLs may remain in browser history.

There are no accounts, passwords, API keys, cookies, or public management routes.

## Mode isolation

The download mode exposes only:

- the share page
- metadata-listed file downloads
- a ZIP containing that share's files

The upload mode exposes only:

- the upload form
- multipart POST submission

Upload mode has no listing, preview, download, deletion, or management routes. Run the modes with separate storage roots and separate service processes or instances.

## Upload limits

Upload links enforce:

- per-file size
- maximum file count
- aggregate size across the share
- a global concurrency cap
- a per-share directory budget for uploaded folder trees
- a configurable free-space reserve

Uploads are streamed to a temporary batch tree and committed only after the complete multipart request passes validation. Failed requests do not leave committed partial batches. Activity is rechecked at the final commit boundary; a request that passes that check may finish committing even if the link expires during the metadata write.

Limits bound resource use but are not a complete abuse-prevention system. Use a reverse proxy, monitoring, and short expirations for public-facing deployments.

## Filesystem safety

- Tokens, object IDs, and batch IDs are validated before path construction.
- Upload paths are treated as untrusted: absolute paths, traversal, control characters, and unsafe components are rejected, and each component is sanitized before use under a batch directory.
- The upload page uses a hash-pinned inline script and same-origin XHR under a restrictive Content Security Policy.
- Symlinks and special files are rejected during download creation.
- Metadata is written atomically.
- Per-share `flock` locks coordinate readers, uploads, revocation, purge, and cleanup.

The service requires storage with reliable `flock`, Unix permissions, and same-filesystem atomic rename. Windows is not supported.

## Logging

Application logs do not include request URLs or capability tokens. Configure the reverse proxy to retain useful request metadata while redacting tokens from request URIs, referrers, and redirect `Location` headers.

If the proxy cannot redact one of those fields, disable that field or avoid logging it. Avoid query-string logging, request-body logging, and third-party analytics on share pages.

## Data at rest

`fileshare` does not encrypt data at rest. Protect the host, storage filesystem, snapshots, and backups. Data roots should be owned by the service identity and inaccessible to other local users.

Expired and revoked shares retain their data until explicitly purged. Include retained data in capacity planning and backups.

## Network copyleft

This project is licensed under AGPL-3.0. If you modify the software and provide it to users over a network, those users must be offered the corresponding source of your modified version.

See [LICENSE](../LICENSE) for the complete terms.
