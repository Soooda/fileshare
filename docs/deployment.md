# Deployment

## Standalone binary

Build a static binary:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o fileshare .
```

Run the two modes with separate roots:

```bash
fileshare serve --mode download --root ./data/downloads --addr 127.0.0.1:18080
fileshare serve --mode upload --root ./data/uploads --addr 127.0.0.1:18081
```

Keep both listeners private and place them behind a TLS reverse proxy.

## Docker Compose

The example files are under `examples/`. Relative paths are resolved from the directory containing the first Compose file.

```bash
cp examples/.env.example examples/.env
```

Edit `examples/.env`:

```text
FILESHARE_UID=1000
FILESHARE_GID=1000
FILESHARE_DATA_DIR=./data
DOWNLOAD_DOMAIN=download.example.com
UPLOAD_DOMAIN=upload.example.com
ACME_EMAIL=admin@example.com
```

Use the numeric values from `id -u` and `id -g` when the container should write as your current user.

Create and permission the data directories:

```bash
mkdir -p examples/data/downloads examples/data/uploads
sudo chown -R "$(id -u):$(id -g)" examples/data
```

Start only the application containers:

```bash
docker compose --env-file examples/.env -f examples/compose.yaml up -d --build
```

The application containers publish no ports.

## Bundled Caddy

The Caddy overlay adds the only public listeners:

```bash
docker compose --env-file examples/.env \
  -f examples/compose.yaml \
  -f examples/compose.caddy.yaml \
  up -d --build
```

Before starting Caddy:

1. Create DNS A/AAAA records for both configured domains pointing to the server.
2. Ensure ports 80 and 443 are reachable.
3. Ensure the configured ACME email is correct.

Caddy obtains and renews certificates automatically. The example Caddyfile:

- routes only `/s/*` to the download service
- routes only `/u/*` to the upload service
- returns 404 for every other public path
- keeps `/healthz` internal
- redacts capability tokens from access logs

## Existing Docker reverse proxy

Attach your existing reverse proxy container to the Compose-created network. The network is named `backend` within the Compose project, so its Docker name is `<project>_backend`. With the provided files, the default project name is usually `examples`, producing `examples_backend`.

Configure the proxy to preserve the original `Host` header and route:

```text
download hostname /s/*  -> share-download:8080
upload hostname   /u/*  -> share-upload:8080
```

Do not expose the application containers directly to the Internet.

## Host-based reverse proxy

Use the loopback-only override:

```bash
docker compose --env-file examples/.env \
  -f examples/compose.yaml \
  -f examples/compose.external-proxy.yaml \
  up -d --build
```

The override publishes:

```text
127.0.0.1:18080 -> share-download:8080
127.0.0.1:18081 -> share-upload:8080
```

Configure the host proxy to terminate TLS and forward to those addresses.

## Reverse-proxy requirements

A production proxy must:

- use TLS for public links
- preserve the original `Host` header
- support request bodies at least as large as the configured upload quota
- avoid small request-body limits
- use timeouts appropriate for large uploads and ZIP downloads
- redact capability tokens from access logs
- avoid caching share pages or file responses

## Health checks

Each application server exposes `GET /healthz` and returns `ok`. Keep this endpoint internal and probe it from the Compose network or your monitoring system. The `scratch` runtime image intentionally contains no shell or HTTP client.

## Permissions and storage

The application containers run as the numeric UID/GID configured in `examples/.env`. The bind-mounted directories must be writable by that identity.

Recommended permissions:

```bash
sudo chown -R "$(id -u):$(id -g)" examples/data
sudo chmod -R 700 examples/data
```

Use storage that supports `flock`, Unix permissions, and same-filesystem atomic rename. Network filesystems may not provide consistent locking semantics.

## Backups

Include both data roots in normal backups. Stop the service or snapshot the filesystem for a consistent backup. Protect backups because they contain share contents and capability tokens.

## Upgrades

```bash
git pull
docker compose --env-file examples/.env -f examples/compose.yaml build
docker compose --env-file examples/.env -f examples/compose.yaml up -d
```

If you use the Caddy overlay, include the same overlay in the final `up` command.
