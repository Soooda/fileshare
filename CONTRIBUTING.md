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

## Workflow

- `main` is the integration branch. Direct commits are the default for small, focused changes.
- Pull requests are optional for discussion, larger changes, or early review; they are not required.
- Push only coherent, tested work. Do not push incomplete or known-broken changes.
- If `main` becomes red, fix forward or revert the offending commit. Do not force-push or rewrite `main`.
- Wait for CI to pass on the exact commit before creating a release tag.

## Before pushing to main

```bash
gofmt -w .
go test ./...
go vet ./...
go build ./...
go test -race ./...
git diff --check
```

Add tests for behavior changes, especially security-sensitive paths such as token validation, path handling, upload limits, expiration, revocation, and cleanup.

## CLI help maintenance

Command help, `docs/cli.md`, and `man/fileshare.1` are generated from the registry in `help.go`. When changing commands, flags, defaults, environment variables, or examples, update the registry and regenerate both checked-in artifacts:

```bash
UPDATE_CLI_DOC=1 go test ./... -run TestCLIDocumentation
```

Do not edit generated documentation manually. Keep help tests passing for every command and nested subcommand.

## Versioning

Product versions follow [Semantic Versioning](https://semver.org/):

- During `0.x`, completed features bump the MINOR version, fixes bump the PATCH version, and breaking changes are allowed but must be documented.
- At `1.0.0` and later, MINOR adds backward-compatible functionality, PATCH adds backward-compatible fixes, and MAJOR introduces breaking changes.
- Bump the version after each completed feature and before starting the next one. A version bump does **not** automatically create a tag or release.
- Policy and release-tooling changes may remain under `Unreleased` until the next product version bump.
- Update `version.go`, `CHANGELOG.md`, and affected documentation together.
- Create an annotated `vMAJOR.MINOR.PATCH` tag only when explicitly publishing a release, after CI is green.

Product versions are independent of storage schema versions. The metadata schema constants in `store.go` may change without changing the product version, and compatibility requirements still apply.

See [docs/releases.md](docs/releases.md) for the manual publication process and [docs/roadmap.md](docs/roadmap.md) for the v1.0.0 readiness checklist.

## Repository hygiene

- Do not commit data directories, logs, binaries, `.env` files, capability tokens, credentials, or personal information.
- Use synthetic test data.
- Keep documentation and examples portable.
- Do not include production hostnames, IP addresses, home directories, or infrastructure names.

Maintainers publishing a release should follow [docs/releases.md](docs/releases.md).

## License

By contributing, you agree that your contributions will be licensed under AGPL-3.0.
