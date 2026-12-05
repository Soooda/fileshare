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

Upload mode has no listing, preview, download, deletion, or management routes. Run the modes with separate storage roots and separate containers.

## Upload limits

Upload links enforce:

- per-file size
- maximum file count
- aggregate size across the share
- a global concurrency cap
- a configurable free-space reserve

Uploads are streamed to temporary object directories and committed only after the complete multipart request passes validation. Failed requests do not leave committed partial files.

Limits bound resource use but are not a complete abuse-prevention system. Use a reverse proxy, monitoring, and short expirations for public-facing deployments.

## Filesystem safety

- Tokens and object IDs are validated before path construction.
- User-supplied filenames never become filesystem paths directly.
- Symlinks and special files are rejected during download creation.
- Metadata is written atomically.
- Per-share `flock` locks coordinate readers, uploads, revocation, purge, and cleanup.

The service requires storage with reliable `flock`, Unix permissions, and same-filesystem atomic rename. Windows is not supported.

## Logging

Application logs do not include request URLs or capability tokens. The example Caddy configuration retains useful request metadata while redacting tokens from request URIs, referrers, and redirect `Location` headers.

If you use another reverse proxy, configure equivalent token redaction, including HTTP-to-HTTPS redirects. Avoid query-string logging, request-body logging, and third-party analytics on share pages.

## Data at rest

`fileshare` does not encrypt data at rest. Protect the host, storage filesystem, snapshots, and backups. Data roots should be owned by the service identity and inaccessible to other local users.

Expired and revoked shares retain their data until explicitly purged. Include retained data in capacity planning and backups.

## Network copyleft

This project is licensed under AGPL-3.0. If you modify the software and provide it to users over a network, those users must be offered the corresponding source of your modified version.

See [LICENSE](../LICENSE) for the complete terms.
