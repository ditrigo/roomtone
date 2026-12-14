"""Read-only checks shared by deployment and backup."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from urllib.request import urlopen


def check_package(root, image, pull, mirror):
    manifest = root / "release.json"
    if not manifest.exists():
        if mirror:
            raise RuntimeError("--mirror is only available in a release bundle.")
        return
    release = json.loads(manifest.read_text())
    if not isinstance(release, dict) or not isinstance(release.get("image"), str):
        raise RuntimeError("Invalid release.json. Extract the release bundle again.")
    expected = release["image"]
    if not pull:
        raise RuntimeError("This bundle requires ./scripts/deploy --pull.")
    if mirror:
        # Keep the tag or digest identical, even when changing registries.
        ref = expected.split("@", 1)[1] if "@" in expected else expected.rsplit(":", 1)[1]
        suffix = ("@" if "@" in expected else ":") + ref
        if not mirror.endswith(suffix):
            raise RuntimeError(f"The mirror must use the bundle version {suffix}.")
        expected = mirror
    if image != expected:
        raise RuntimeError(
            f"Bundle expects {expected}, but Compose selected {image}. "
            f"Set ROOMTONE_IMAGE={expected} in .env and check shell overrides. "
            "For a mirror, also pass --mirror IMAGE."
        )

    return {} if mirror else release.get("archives", {})


def load_release_archive(archives, image):
    platform = subprocess.check_output(
        ["docker", "version", "--format", "{{.Server.Os}}/{{.Server.Arch}}"], text=True
    ).strip()
    entry = archives.get(platform.removeprefix("linux/"))
    if not platform.startswith("linux/") or not entry:
        raise RuntimeError(f"No release image for {platform}.")
    print(f"Registry pull failed. Downloading the {platform} image from GitHub Releases for verification.", file=sys.stderr)
    with tempfile.TemporaryDirectory(prefix="roomtone-image-") as directory:
        path = Path(directory) / "image.tar.gz"
        digest = hashlib.sha256()
        size = 0
        with urlopen(entry["url"], timeout=120) as response, path.open("wb") as stream:
            while chunk := response.read(1024 * 1024):
                size += len(chunk)
                if size > entry["size"]:
                    raise RuntimeError("Release image exceeds the expected size.")
                stream.write(chunk)
                digest.update(chunk)
        if size != entry["size"] or digest.hexdigest() != entry["sha256"]:
            raise RuntimeError("Release image size or checksum mismatch.")
        subprocess.run(["docker", "image", "load", "--input", path], check=True)
    subprocess.run(["docker", "image", "inspect", image], stdout=subprocess.DEVNULL, check=True)


def nearest_parent(path):
    while not path.exists():
        path = path.parent
    return path


def estimate(roots, destination):
    total = 0
    for root, excluded in roots:
        if destination.is_relative_to(root.resolve()):
            raise RuntimeError(f"Choose a backup directory outside {root}.")
        for directory, dirs, names in os.walk(root, onerror=raise_error):
            folder = Path(directory)
            if folder == root and excluded in dirs:
                dirs.remove(excluded)
            for name in names:
                item = folder / name
                if not item.is_symlink() and item.is_file():
                    total += item.stat().st_size
    free = shutil.disk_usage(nearest_parent(destination)).free
    print(f"Snapshot estimate: {total / 2**30:.2f} GiB before compression (excluding Caddy), "
          f"{free / 2**30:.2f} GiB free at {destination}.", file=sys.stderr)
    if free < total:
        raise RuntimeError("Insufficient space for the estimated uncompressed backup. Choose another destination.")


def raise_error(error):
    raise error


def check_mounts(paths, compose):
    bindings = {
        "roomtone": {"/data": "Roomtone data", "/imports": "Managed uploads",
                     "/external-music": "Music directory", "/run/secrets/roomtone_key": "Roomtone key"},
        "navidrome": {"/data": "Navidrome data", "/imports": "Managed uploads", "/music": "Music directory"},
    }
    for service, labels in bindings.items():
        container = compose("ps", "--all", "--quiet", service, capture=True).stdout.strip()
        if not container:
            continue
        mounts = subprocess.check_output(["docker", "inspect", "--format", "{{json .Mounts}}", container], text=True)
        for mount in json.loads(mounts):
            label = labels.get(mount["Destination"])
            if label and Path(mount["Source"]).resolve() != paths[label].resolve():
                raise RuntimeError(f"{label} changed. Back up with the original configuration before moving data.")


def preview(model, paths, destination, compose):
    image = model["services"]["roomtone"]["image"]
    running = compose("ps", "--quiet", "roomtone", capture=True).stdout.strip()
    if running:
        version = compose("exec", "-T", "roomtone", "/roomtone", "version", capture=True, check=False)
        current = json.loads(version.stdout)["version"] if version.returncode == 0 else "unknown"
        print(f"Current version: {current}")
    else:
        print("Current version: no running Roomtone container")
    print(f"Target image: {image}")
    for label, path in paths.items():
        free = shutil.disk_usage(nearest_parent(path)).free
        print(f"{label}: {path} ({free / 2**30:.2f} GiB free)")
    if destination:
        print("Backup includes both databases, managed uploads, key and local Caddy data when configured.")
        print("Back up .env and external MUSIC_DIR separately.")
        estimate([(paths["Roomtone data"], None), (paths["Navidrome data"], "cache"),
                  (paths["Managed uploads"], ".staging")], destination.resolve())
    else:
        print("No backup requested. Use --backup for an existing installation.")
