# Contributing

Thanks for contributing to `fileshare`.

## Project constraints

- Keep the runtime standard-library-only.
- Preserve credential-free capability-link behavior.
- Keep download and upload modes isolated.
- Do not add public management or authentication routes.
- Preserve retention-safe expiration and revocation.
- Keep uploads streaming and all-or-nothing.
- Document security-relevant changes.

## Supported platforms

The project targets Linux and Unix-like systems with `flock`, `statfs`, Unix permissions, and same-filesystem atomic rename. Windows is not currently supported.

## Before submitting a change

```bash
gofmt -w .
go test ./...
go vet ./...
go build ./...
go test -race ./...
```

Add tests for behavior changes, especially security-sensitive paths such as token validation, path handling, upload limits, expiration, revocation, and cleanup.

## Repository hygiene

- Do not commit data directories, logs, binaries, `.env` files, capability tokens, credentials, or personal information.
- Use synthetic test data.
- Keep documentation and examples portable.
- Do not include production hostnames, IP addresses, home directories, or infrastructure names.

Maintainers publishing a release should follow [docs/releases.md](docs/releases.md).

## License

By contributing, you agree that your contributions will be licensed under AGPL-3.0.
