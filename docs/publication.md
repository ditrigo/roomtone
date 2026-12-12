# Preparing a public Roomtone release

## Before tagging

Run the [development checks](development.en.md), `./scripts/test-empty-install` and `./scripts/test-draft`. Have a new contributor follow the [installation guide](self-hosting.md). Check that the README links, screenshots, third-party notices and vulnerability reporting channel are current. Keep signing material outside the tree. The first public build has no earlier public tag. Subsequent tagged builds must exercise the previous public bundle.

## Release verification

A release tag starts the draft workflow. A failed image build leaves the draft unpublished. Check both Linux architectures, the matching tagged sources in `roomtone-source.tar.gz`, audio source archive, Compose bundle and SHA-256 files. Verify that the Git archive commit matches the release tag. The initial local source-only snapshot has no commit and serves as input for the new repository. The final gate downloads the assets again and rejects missing, stale or changed files. Increase the Android version code before shipping a new APK. CI checks the package ID, version name, signature and increasing version code against the latest signed release. For an APK verify signing identity and update the previous installation while preserving an offline track. Without signing credentials the release notes must state that no APK is included.

Enable private vulnerability reporting and secret push protection where available. Before announcing a release, verify anonymous access to the repository, tagged sources and release. The public install job uses fresh AMD64 and ARM64 hosts. To repeat it manually, use a checkout of the matching tag with tags fetched, Docker Compose, Python 3.12+, Node, FFmpeg and zbarimg. This creates disposable installations on ports 18780 and 18743. Set PREVIOUS_TAG to the preceding public tag when checking an upgrade. Leave it unset for the first release.

```sh
npm ci --prefix apps/web
(cd apps/web && npx playwright install --with-deps chromium)
# Use a clean checkout of the exact release tag
tag=$(git describe --exact-match --tags HEAD)
./scripts/test-public-install ditrigo/roomtone "$tag" "${PREVIOUS_TAG:-}"
```

The check downloads the source and Compose archives with their SHA-256 files, compares the source commit to the tag and uses an empty Docker configuration. It imports a synthetic track, checks playback in Chromium, redeems a QR code with a simulated phone and revokes its session. With a previous tag it also upgrades the older package, checks the queue and restores the snapshot into a separate Compose project. The first release exercises recovery with its own bundle. Confirm camera pairing on a physical phone separately. Record results in the [verification log](plan.md).
