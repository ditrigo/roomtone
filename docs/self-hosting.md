# Operating Roomtone

[Русский](operations.md) · [Install from source or a release](../README.md)

## Choose where to listen

Start with `./scripts/init`. In a release bundle use `./scripts/deploy --pull`. In a source checkout use `./scripts/deploy`. Run these commands on the Docker host. For an existing library set MUSIC_DIR to a readable directory. Roomtone mounts it read-only. Keep MANAGED_MUSIC_DIR separate for uploaded originals.

| Location | Configuration | First check |
| --- | --- | --- |
| This computer | Keep localhost and 127.0.0.1. Use the local Caddy root certificate from the README. | Open the printed HTTPS URL on this computer. |
| Home network | Set ROOMTONE_DOMAIN to a name resolvable by the phone, e.g. roomtone.home.arpa. Set ROOMTONE_BIND to the server's LAN address. For a private name put `tls internal` inside the site block of infra/Caddyfile. | Verify the local CA with your administrator, install it on the phone and open the server's HTTPS address. |
| Existing Traefik | Set COMPOSE_FILE to `compose.yaml:infra/compose.traefik.yaml` and ROOMTONE_PROXY_BIND to the private server IP. Route HTTPS to port 8080 on that address. Restrict backend access to the proxy. | Check /readyz through the proxy. Ensure uploads can carry a 1 GiB file plus multipart overhead. |

Sign in as the owner. Choose **Add music**, select an audio file, wait for the import link and play it. To pair Android, open /android in the signed-in desktop browser using the network URL. Generate a QR code, scan it in the app, confirm the six digits in the browser and finish sign-in on the phone. Remove old sessions in **Settings → Signed-in devices**. On a phone localhost points to the phone itself.

## Upgrade a release bundle

Keep the previous package. Save the original .env, any custom proxy configuration and the external MUSIC_DIR separately. Before changing the Compose files or paths, take a snapshot with the old configuration.

```sh
./scripts/maintenance backup
./scripts/maintenance verify /path/to/roomtone-snapshot.tar.gz
```

Keep the archive and its adjacent .sha256 file together. The archive includes the two databases, managed originals, session key and local Caddy data when present. On file systems supporting reflinks on the backup destination, Roomtone resumes services after cloning the stopped data. Otherwise services stay stopped during archiving. Allow space for the uncompressed data. Verification and restore extract to the temporary directory. Set TMPDIR to a large disk if necessary.

Extract the new package into the same project directory. Keep .env and change only ROOMTONE_IMAGE to match the new .env.example. Review custom changes to infra/Caddyfile before restarting.

```sh
docker compose config --images
./scripts/deploy --pull --backup --dry-run
./scripts/deploy --pull --backup
./scripts/doctor
```

Compare the reported version to the intended tag. Check /readyz, sign in and play an existing track. A registry mirror requires both ROOMTONE_IMAGE and `--mirror IMAGE` with the same tag or digest as release.json.

## Restore or roll back

Use the matching old bundle in a fresh directory with a distinct Compose project name, unused ports, empty data directories and a new path for the restored key. Recreate .env from your saved settings and update the paths. Create the external music directory and put back the external collection. Avoid running init before restoration because it creates a key. Never open migrated databases with an older server.

```sh
./scripts/maintenance restore /path/to/roomtone-snapshot.tar.gz
./scripts/deploy --pull
./scripts/doctor
```

Check a track, playlist and queue position before switching clients. For startup failures use `docker compose ps -a` and `docker compose logs --tail=100 roomtone navidrome`. Check mounts and permissions if files are missing. Administrators can export aggregate diagnostics from **Settings → Music service**. Review any logs separately before sharing.

## Compatibility during upgrades

Web ships with the server. Keep them on the same release. The v1 client contract uses additive optional fields. Changes to required fields or meanings need a migration and a documented transition. Android can send a full queue if an older server rejects progress-only updates with HTTP 405. A missing metadata provider disables external lookups while local playback remains available. Check the [verification record](plan.md) for tested combinations. A shared JSON example alone does not establish support for an untested APK/server pair.

### Support and migration policy

For a server upgrade, test the current and immediately preceding Android versions against the candidate. Also test the new Android client against the previous server so phones can update first. Older combinations are outside the tested window. Review the release notes before skipping versions. If an upgrade requires a newer client, document the minimum version and the upgrade order before publishing. Retain the previous APK and the server bundle, including the original configuration.

Roomtone applies its numbered SQLite migrations in order at startup. Each step commits its schema version together with its SQL changes. A later failure can leave earlier steps committed. The server refuses to open a newer schema. Navidrome has its own database. For recovery, restore both databases, managed originals and the matching key from the same backup using the procedure above. Files added and listening activity recorded after that snapshot are outside the recovery point. Pause uploads and edits during a planned cutover, including while a snapshot is compressed.

For Android, install the new APK over the existing application. Uninstalling first can remove offline downloads. Verify the signing identity, update with the network available, then turn off connectivity and try a previously downloaded track before retiring the old server.
