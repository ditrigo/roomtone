#!/usr/bin/env python3
"""Exercise two bundles with real Compose configuration, without pulling images."""
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
from unittest.mock import patch

from preflight import estimate

ROOT = Path(__file__).resolve().parents[1]
env = {k: v for k, v in os.environ.items() if not k.startswith(("COMPOSE_", "ROOMTONE_"))}
env["COMPOSE_PROJECT_NAME"] = f"roomtone-package-{os.getpid()}"


def run(*args, expected=0):
    result = subprocess.run(args, cwd=project, env=env, text=True, capture_output=True)
    assert result.returncode == expected, (args, result.stderr, result.stdout)
    return result.stdout + result.stderr


def install(version):
    image = f"ghcr.io/ditrigo/roomtone:{version}"
    run(sys.executable, ROOT / "scripts/package-install.py", "--image", image, "--output", archive)
    with tarfile.open(archive) as source:
        source.extractall(root, filter="data")
    return image


def snapshot():
    return {p: p.stat().st_mtime_ns for p in project.rglob("*")}


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    archive = root / "install.tar.gz"
    project = root / "roomtone"
    project.mkdir()
    old = install("v0.1.12")
    for term in ("ROOMTONE_IMAGE", "docker compose config --images", "./scripts/doctor", "--dry-run"):
        assert term in (project / "INSTALL.md").read_text()
    before = snapshot()
    assert old in run("./scripts/deploy", "--pull", "--dry-run")
    assert "existing installation" in run("./scripts/deploy", "--pull", "--dry-run", "--backup", expected=1)
    env["MUSIC_DIR"] = str(project / "missing")
    assert "MUSIC_DIR" in run("./scripts/deploy", "--pull", "--dry-run", expected=1)
    del env["MUSIC_DIR"]
    assert snapshot() == before
    run("./scripts/init")
    key = project / ".secrets/roomtone-key"
    original = key.read_bytes()
    key.write_bytes(b"malformed")
    assert "64 hexadecimal" in run("./scripts/deploy", "--pull", "--dry-run", expected=1)
    key.write_bytes(original)
    settings = project / ".env"
    settings.write_text(settings.read_text() + "\nROOMTONE_ADMIN=custom-owner\n")
    new = install("v0.1.13")
    conflict = run("./scripts/deploy", "--pull", expected=1)
    assert old in conflict and new in conflict
    settings.write_text(settings.read_text().replace(old, new))
    before = snapshot()
    assert new in run("./scripts/deploy", "--pull", "--dry-run")
    assert snapshot() == before
    assert key.read_bytes() == original and "custom-owner" in settings.read_text()
    mirror = "registry.example:5000/music:v0.1.13"
    env["ROOMTONE_IMAGE"] = mirror
    assert mirror in run("./scripts/deploy", "--dry-run", "--pull", "--mirror", mirror)
    run("./scripts/deploy", "--dry-run", "--pull", "--mirror", old, expected=1)
print("Bundle upgrade, mirror selection and read-only checks passed.")

# Exercise storage boundaries without allocating a large disk.
with tempfile.TemporaryDirectory() as tmp:
    data = Path(tmp) / "data"
    data.mkdir()
    (data / "song").write_bytes(b"music")
    (data / ".staging").mkdir()
    (data / ".staging/partial").write_bytes(b"unfinished")
    sources = [(data, ".staging")]
    with patch("preflight.shutil.disk_usage") as disk:
        disk.return_value.free = 5
        estimate(sources, Path(tmp) / "backup")
        disk.return_value.free = 4
        try:
            estimate(sources, Path(tmp) / "backup")
        except RuntimeError as err:
            assert "Insufficient space" in str(err)
        else:
            raise AssertionError("Low disk space was ignored.")
        try:
            estimate(sources, data / "recursive")
        except RuntimeError as err:
            assert "outside" in str(err)
        else:
            raise AssertionError("Recursive backup was accepted.")
