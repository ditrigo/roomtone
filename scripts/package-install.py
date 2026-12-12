#!/usr/bin/env python3
"""Build a standalone Compose installation bundle for a tagged Roomtone image."""

import argparse
import io
import json
from pathlib import Path
import re
import tarfile

ROOT = Path(__file__).resolve().parents[1]
FILES = (
    "LICENSE", "compose.yaml", "infra/Caddyfile", "infra/navidrome.toml",
    "infra/compose.networks.yaml", "infra/compose.traefik.yaml",
    "scripts/deploy", "scripts/preflight.py", "scripts/deployment.py", "scripts/doctor", "scripts/init",
    "scripts/setup-owner", "scripts/maintenance",
)


def add_text(archive, name, content):
    data = content.encode()
    entry = tarfile.TarInfo(f"roomtone/{name}")
    entry.size = len(data)
    entry.mode = 0o644
    archive.addfile(entry, io.BytesIO(data))


def clean_owner(entry):
    entry.uid = entry.gid = 0
    entry.uname = entry.gname = ""
    return entry


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True, help="published image with an explicit version tag or digest")
    parser.add_argument("--output", type=Path, required=True)
    options = parser.parse_args()
    image = options.image
    name, separator, digest = image.partition("@")
    tag = name.rsplit("/", 1)[-1].partition(":")[2]
    pinned = re.fullmatch(r"sha256:[0-9a-f]{64}", digest) if separator else bool(tag and tag != "latest")
    if not re.fullmatch(r"[a-zA-Z0-9._:/@-]+", image) or not pinned:
        parser.error("--image must be an image reference with an explicit version tag or digest")
    env, replacements = re.subn(r"^# ROOMTONE_IMAGE=.*$", f"ROOMTONE_IMAGE={image}",
                                (ROOT / ".env.example").read_text(), flags=re.MULTILINE)
    if replacements != 1:
        parser.error("Expected one ROOMTONE_IMAGE placeholder in .env.example")
    options.output.parent.mkdir(exist_ok=True, parents=True)
    with tarfile.open(options.output, "w:gz") as archive:
        for name in FILES:
            archive.add(ROOT / name, f"roomtone/{name}", filter=clean_owner)
        add_text(archive, ".env.example", env)
        add_text(archive, "release.json", json.dumps({"image": image}, indent=2) + "\n")
        add_text(archive, "INSTALL.md", """# Install Roomtone

Install Docker with Compose and Python 3.11 or later on the server. If the image is private on GitHub Container Registry,
run `docker login ghcr.io` with a GitHub account that has package access and a classic personal access token with
`read:packages`. See the [GitHub Container registry documentation](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry).

In this directory:

```sh
./scripts/init
# Edit .env to set the music directory, owner name and HTTPS address.
./scripts/deploy --pull
./scripts/doctor
```

The first owner can also be created with `./scripts/deploy --pull --password-file /path/to/owner-password`.
The file contains one password and should be readable only by the operator. Keep your `.env` and both
music directories when upgrading.

## Upgrade in place

Save your current .env and external MUSIC_DIR separately. Before changing paths or Compose files,
take a snapshot with the previous installation. Extract the new bundle in the same project directory.
In your existing .env replace only ROOMTONE_IMAGE with the value from the new .env.example.
Keep the original data paths, key and other settings. Check the image before starting the update.

```sh
docker compose config --images
./scripts/deploy --pull --backup --dry-run
./scripts/deploy --pull --backup
./scripts/doctor
```

Check the running version against the downloaded release. To use a mirror, set ROOMTONE_IMAGE to
its full image reference and add `--mirror IMAGE` to both deploy commands with that same reference.
The tag or digest must match release.json.

Verify archives with `./scripts/maintenance verify /path/to/backup.tar.gz`.
""")


if __name__ == "__main__":
    main()
