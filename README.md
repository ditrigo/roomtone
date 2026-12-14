# Roomtone

[Русский](README.ru.md)

Roomtone is a self-hosted music library for Web and Android, backed by Navidrome. It keeps playlists, favourites, listening history and playback position on your server. The Android app can download music for offline playback. Use your existing music directory, upload files from a client, or do both.

[Install v0.1.0 with Docker Compose](https://github.com/ditrigo/roomtone/releases/tag/v0.1.0) on Linux AMD64 or ARM64. This release includes the server and Web player. The Android app is available as source only.

![Roomtone album view on desktop](docs/screenshots/library.jpeg)

[See the mobile Web player](docs/screenshots/mobile.jpeg).

## Run Roomtone

Install Docker Engine 25 or later with Compose 2.20.2 or later, Git and Python 3.11 or later. Start from the source checkout below. The first build downloads dependencies.

```sh
git clone https://github.com/ditrigo/roomtone.git
cd roomtone
./scripts/deploy
```

The script prepares the Compose environment and data directories, asks for the first owner's password if needed, and waits for the services. Open the HTTPS address it prints and choose **Add music** to import your first track.

To use an existing music directory or change the address, run `./scripts/init` first and edit `MUSIC_DIR`, `ROOMTONE_ADMIN` or the network settings in `.env`, then run `./scripts/deploy`. Keep the loopback binding for a local test. For local HTTPS, export the Caddy root certificate and add it to the trust store of the devices using this server.

```sh
docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./roomtone-local-ca.crt
```

If the registry is unavailable, the release bundle automatically downloads the matching Linux AMD64 or ARM64 image from GitHub Releases and checks its SHA-256 before loading it.

To use a published image, check out the matching release tag and set `ROOMTONE_IMAGE` to `ghcr.io/ditrigo/roomtone-server:` followed by that tag. Run `./scripts/deploy --pull`. Use `./scripts/doctor` to check the build, storage paths and the running stack. For a LAN or publicly reachable installation, use a hostname in the TLS certificate and follow the [operations guide](docs/self-hosting.md).

### Source archives and releases

To install without Git, use **Code → Download ZIP** on GitHub, extract the archive and run `./scripts/deploy` from the directory containing `compose.yaml`. When a [release](https://github.com/ditrigo/roomtone/releases) includes a prebuilt Compose bundle, download `roomtone-compose.tar.gz` and its matching `.sha256` file. Run `sha256sum -c roomtone-compose.tar.gz.sha256` before extracting it, then use `./scripts/deploy --pull` inside the extracted `roomtone` directory.

## Android

Roomtone supports Android 8.0 and later. When the release includes a signed APK, find it and its SHA-256 checksum in [Releases](https://github.com/ditrigo/roomtone/releases) or on your server's `/android` page. Sign in with your server address and credentials, or pair using the QR code on that page. On a phone, use your server's network address in place of `localhost`.

## Project documentation

- [Development roadmap (Russian)](docs/roadmap.md)
- [Contributing](CONTRIBUTING.md) and [development commands](docs/development.en.md)
- [Architecture](docs/architecture.md) and [Roomtone API](contracts/openapi.yaml)
- [External metadata providers](docs/metadata-providers.md)
- [Upgrades, backups and recovery](docs/self-hosting.md)
- [Data and network connections](docs/privacy.md)
- [Security reports](SECURITY.md) and [release notes](CHANGELOG.md)

Roomtone is licensed under [AGPL-3.0-only](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.md) for bundled components and corresponding source downloads.
