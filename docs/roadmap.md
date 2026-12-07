# v1.0.0 roadmap

`fileshare` is currently a pre-1.0 project. The `v1.0.0` tag should be created only when the maintainers are ready to promise the stable compatibility and support behavior defined below.

## Compatibility contract to finalize

- [ ] Document stable CLI commands, flags, environment variables, defaults, and wrapper behavior.
- [ ] Document stable `/s/`, `/u/`, and `/healthz` route behavior, including expiration and revocation responses.
- [ ] Document storage metadata compatibility and the minimum safe rollback version.
- [ ] Confirm version 1 and version 2 metadata remain readable.
- [ ] Confirm supported Unix-like platforms, filesystem requirements, and Linux release architectures.

## Release engineering

- [ ] Validate strict SemVer tags and require annotated tags on `main`.
- [ ] Stamp and verify the product version in release binaries.
- [ ] Run formatting, tests, vet, build, and race checks in the release workflow.
- [ ] Smoke-test release archives, checksums, license inclusion, and native version output.
- [ ] Define prerelease and rollback procedures.

## Security and support

- [ ] Publish a supported-version policy.
- [ ] Document the private vulnerability reporting and advisory process.
- [ ] Review capability-token handling, proxy logging guidance, filesystem permissions, and retention behavior.

## Validation and operations

- [ ] Add automated coverage for health checks, route isolation, and release artifacts.
- [ ] Complete browser end-to-end validation for upload progress, folder uploads, errors, and no-JavaScript fallback.
- [ ] Validate backup, restore, upgrade, and rollback procedures with synthetic data.
- [ ] Resolve known high-priority correctness or security issues before tagging.

## Release decision

- [ ] Review the changelog and upgrade notes.
- [ ] Confirm `main` is green and all intended changes are committed.
- [ ] Explicitly approve the v1.0.0 compatibility contract.
- [ ] Create the annotated `v1.0.0` tag and publish the release.

Until these items are complete, releases remain pre-1.0 and the compatibility contract may evolve.
