# Working on Roomtone

[Русский](development.md) · [Contributing](../CONTRIBUTING.md)

Use a local Linux checkout with Docker Compose, Python 3.12+, FFmpeg, OpenSSL, Go matching apps/backend/go.mod and Node 22.13+ or 24+. Install `zbarimg` (Ubuntu package `zbar-tools`) to run the browser QR test. It is required in CI and skipped locally when unavailable. Run from the repository root. The test stack uses generated audio, a local certificate and isolated accounts.

```sh
npm ci --prefix apps/web
(cd apps/web && npx playwright install chromium)
./scripts/test-stack up
python3 scripts/api-smoke.py
python3 scripts/test-imports.py
npm --prefix apps/web run test:e2e
./scripts/test-stack down
```

Open https://localhost:18443 while the stack runs. Use the local fixture account roomtone-admin and ROOMTONE_TEST_PASSWORD from scripts/test-stack. Keep this stack on loopback. The standalone restore scenario runs through `./scripts/test-empty-install` on separate ports.

For a first UI change edit the paired English and Russian strings in apps/web/src/locales. Rebuild the fixture with `./scripts/test-stack up`. Set ROOMTONE_LAYOUT_SHOTS=1 when running the layout tests to save screenshots for both languages. For API changes update contracts/openapi.yaml, regenerate types with `npm --prefix apps/web run contract` and check Android DTOs against contracts/examples.

```sh
(cd apps/backend && go vet ./... && go test -race ./...)
(cd apps/web && npm run lint && npm test && npm run build)
(cd apps/android && ./gradlew :app:ktlintCheck :app:detekt :app:testDebugUnitTest :app:lintDebug)
python3 scripts/test-package.py
python3 examples/metadata-provider/test_provider.py
```

Android builds use JDK 17 or 21 and Android SDK 36 with build-tools 36.0.0. For the connected test commands see [the integration workflow](../.github/workflows/ci.yml). To exercise a bundle upgrade and rollback, run `./scripts/test-upgrade v0.1.12` with the previous release tag available locally. It builds two images, starts a loopback registry and isolated projects on ports 18780 and 18743, then cleans them up.

For new integrations start with the [local metadata example](metadata-providers.md#try-a-local-example).

### Android upgrade check

On a disposable API 35 emulator with a fresh user profile, run the standard test stack with its default password. Build the previous tag's Debug APK and both current APKs under the same Android debug signing identity. The previous tag must exist in the local repository.

```sh
previous_dir=$(mktemp -d)
git archive v0.1.12 apps/android LICENSE contracts | tar -x -C "$previous_dir"
(cd "$previous_dir/apps/android" && ./gradlew :app:assembleDebug)
(cd apps/android && ./gradlew :app:assembleDebug :app:assembleDebugAndroidTest)
./scripts/test-android-upgrade "$previous_dir/apps/android/app/build/outputs/apk/debug/app-debug.apk"
```

The test downloads Night Platform, disables network access and replaces the APK with adb install -r. It requires the same account to play the downloaded track offline, then removes both test packages and restores networking. This covers Debug data continuity. For signed builds run `scripts/check-apk-update NEW.apk X.Y.Z PREVIOUS.apk` with Android SDK Build Tools 36.0.0. Also test the actual signed release on a device with a trusted HTTPS server before distribution.
