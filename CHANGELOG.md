# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and product versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Comprehensive `--help`, `-h`, and `fileshare help <command> [<subcommand>]` output with precise options, defaults, constraints, and examples.
- Generated CLI reference and `man/fileshare.1` page.
- Automatic terminal syntax highlighting with `FILESHARE_COLOR`, `NO_COLOR`, `CLICOLOR`, and `TERM` support.
- `fileshare version` and `fileshare --version`.
- Direct-to-`main` contribution and version-bump policy.
- v1.0.0 readiness roadmap.

### Changed

- Source version advanced to `v0.3.0`; no tag or release was created.
- Release archives now include the generated man page.

### Fixed

- Corrected the deployment install example to the current `v0.2.0` release.
- Command help now exits successfully, avoids configuration side effects, and no longer leaks `flag: help requested`.
- Nested `download list` and `upload list` reject unexpected trailing arguments instead of ignoring them.

## [0.2.0] - 2026-12-08

### Added

- Real-time overall upload progress with processing, success, and error states.
- Folder selection and version 2 upload batch trees that preserve relative paths.
- `share-upload files <token>` for owner-side payload listing.
- Cumulative per-share directory budgets and stricter upload path validation.

### Changed

- Uploads commit as one atomic batch tree instead of one opaque object directory per file.
- Metadata version 1 remains readable; version 2 is upload-only and upgrades legacy upload shares lazily.
- Janitor cleanup now removes stale staging trees and unreferenced batches without touching committed shares.

### Compatibility

- Existing version 1 download and upload metadata remains readable.
- Older binaries reject version 2 upload metadata rather than silently rewriting it.

## [0.1.0] - 2026-12-07

### Added

- Credential-free download and upload share modes.
- Capability-link CLI, portable wrappers, streaming ZIP downloads, upload limits, expiration, revocation, and explicit purge commands.
- Continuous integration, release archives, documentation, and AGPL-3.0 licensing.

[Unreleased]: https://github.com/Soooda/fileshare/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/Soooda/fileshare/releases/tag/v0.2.0
[0.1.0]: https://github.com/Soooda/fileshare/releases/tag/v0.1.0
