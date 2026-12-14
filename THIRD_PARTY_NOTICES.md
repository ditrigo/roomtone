# Third-party components

Roomtone source is licensed under [AGPL-3.0-only](LICENSE). Third-party components retain the terms of their own licenses.

| Component | How it is distributed | Where to find its terms and source |
| --- | --- | --- |
| Go dependencies | Linked into the Roomtone executable | `/third-party-go.txt` in the server and pinned versions in `apps/backend/go.mod` and `go.sum`. |
| Web dependencies and fonts | Packaged in the Web application | `/third-party-web.txt` in the server, source versions in `apps/web/package-lock.json`. |
| Android dependencies and fonts | Bundled with the APK | [Android notices and license texts](apps/android/licenses/README.txt) and `apps/android/app/gradle.lockfile`. |
| Caddy and Navidrome | Compose pulls the pinned upstream images separately | Upstream [Caddy source](https://github.com/caddyserver/caddy) and [Navidrome source](https://github.com/navidrome/navidrome). Image versions and digests are recorded in `compose.yaml`. |
| FFmpeg and its runtime libraries | The Roomtone OCI image copies the executable and libraries from the pinned Alpine-based upstream image | `/third-party-audio.txt`, `/third-party-audio-sources.tsv` and `/licenses/GPL-3.0.txt` in the server. The same [GitHub release](https://github.com/ditrigo/roomtone/releases) as the OCI tag carries `roomtone-audio-sources.tar.gz`. |

## Corresponding source for the audio decoder

The source archive includes the exact Alpine recipes (including their build options), local patches and source archives checked against the recipes' SHA-512 sums. The package inventory records architecture, package version, licensing metadata and the Alpine recipe Git commit. `infra/Dockerfile` shows how Roomtone copies and launches the decoder. Roomtone starts FFmpeg as a separate process.

To generate the corresponding source archive for a custom image, build the inventory target for the same architectures and run:

```sh
docker buildx build --platform linux/amd64,linux/arm64 --target audio-source-inventory \
  --output type=local,dest=./artifacts/audio-inventory -f infra/Dockerfile .
python3 scripts/package-audio-sources.py --series v3.22 \
  --output ./artifacts/roomtone-audio-sources.tar.gz \
  ./artifacts/audio-inventory/*/third-party-audio-sources.tsv
```

The Alpine series must match the pinned decoder image. Keep corresponding source available alongside any OCI image you redistribute. When deploying a modified Roomtone for network users, set `ROOMTONE_SOURCE_URL` to the corresponding source and rebuild so the Web app's source link points to that version.
