# Changelog

## Unreleased

- Check the release image, mounted paths and backup capacity before upgrading. Preview a deployment with `scripts/deploy --dry-run`.
- Resume playback from Home, preserve fast search input and clarify phone setup on local addresses. Refresh mobile controls and bundle Cyrillic fonts.
- Resume services before compressing backups when copy-on-write snapshots are available. Add a downloadable administrator diagnostics report.
- Test client compatibility with shared examples, separate playback synchronization and include a runnable metadata provider.
- Test upgrade and recovery with a previous tag. Verify release assets in a draft before publishing.

## 0.1.12

- Publish a standalone Compose installation bundle and support first-owner provisioning from a password file.
- Verify backup archives offline, including SQLite integrity and the session key fingerprint.
- Show the server build, free storage, pending imports and audio analysis in diagnostics.
- Resume catalogue metadata jobs and pending audio analysis across restarts.
- Add `scripts/deploy` and `scripts/doctor` for first-time setup, upgrades with a backup and health checks.
- Adopt AGPL-3.0-only for Roomtone and include the license in the Web and Android builds.
- Connect optional metadata services over a versioned HTTP contract. New installations start without an external provider. Existing catalog edits and previously saved metadata are retained.
- Include a per-architecture inventory of the audio decoder and its libraries, and publish matching Alpine sources with releases.
- Publish server images independently of Android signing. Releases can also include a signed APK and checksum.

## 0.1.11

- Package the Web assets with permissions suitable for the unprivileged Roomtone process.
- Include browser and home-screen icons.
