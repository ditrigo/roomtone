#!/usr/bin/env python3
"""Prepare, deploy and diagnose a Roomtone Compose installation."""

import argparse
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys

from preflight import check_mounts, check_package, load_release_archive, preview

ROOT = Path(__file__).resolve().parents[1]
KEY_PATTERN = re.compile(rb"[0-9a-fA-F]{64}")


def compose(*args, capture=False, check=True):
    return subprocess.run(
        ["docker", "compose", *args], cwd=ROOT, text=True, check=check,
        stdout=subprocess.PIPE if capture else None,
    )


def config():
    return json.loads(compose("config", "--format", "json", capture=True).stdout)


def bind_path(model, service, target):
    for mount in model["services"][service]["volumes"]:
        if mount["target"] == target and mount["type"] == "bind":
            return Path(mount["source"])
    raise RuntimeError(f"Configure a bind mount for {service}:{target}.")


def paths(model):
    return {
        "Music directory": bind_path(model, "roomtone", "/external-music"),
        "Managed uploads": bind_path(model, "roomtone", "/imports"),
        "Roomtone data": bind_path(model, "roomtone", "/data"),
        "Navidrome data": bind_path(model, "navidrome", "/data"),
        "Roomtone key": Path(model["secrets"]["roomtone_key"]["file"]),
    }


def prepare_env():
    os.umask(0o077)
    env = ROOT / ".env"
    env_disabled = os.environ.get("COMPOSE_DISABLE_ENV_FILE", "").lower() in ("true", "1")
    if env.exists() or os.environ.get("COMPOSE_ENV_FILES") or env_disabled:
        return
    template = (ROOT / ".env.example").read_text()
    template = template.replace("ROOMTONE_UID=1000", f"ROOMTONE_UID={os.getuid()}")
    template = template.replace("ROOMTONE_GID=1000", f"ROOMTONE_GID={os.getgid()}")
    with env.open("x") as output:
        output.write(template)
    print(f"Created {env} from .env.example.", flush=True)


def validate_key(key):
    if not key.is_file():
        raise RuntimeError(f"Roomtone key is missing or is not a regular file: {key}")
    with key.open("rb") as stream:
        data = stream.read(1025)
    if len(data) > 1024 or not KEY_PATTERN.fullmatch(data.strip()):
        raise RuntimeError(f"Roomtone key must contain 64 hexadecimal characters: {key}")


def prepare(model, *, dry_run=False):
    items = paths(model)
    music = items["Music directory"]
    if music == ROOT / "music" and not music.exists():
        if not dry_run:
            music.mkdir(exist_ok=True)
    elif not music.is_dir():
        raise RuntimeError(f"Music directory does not exist: {music}. Check MUSIC_DIR or create the directory.")
    key = items["Roomtone key"]
    if not key.exists() and not key.is_symlink():
        db_path = model["services"]["roomtone"].get("environment", {}).get("ROOMTONE_DB", "/data/roomtone.sqlite")
        database = Path(db_path or "/data/roomtone.sqlite")
        if database.is_relative_to("/data") and (items["Roomtone data"] / database.relative_to("/data")).exists():
            raise RuntimeError(f"The Roomtone database already exists. Restore its original key to {key}.")
        if not dry_run:
            key.parent.mkdir(parents=True, exist_ok=True)
            with key.open("x") as output:
                output.write(secrets.token_hex(32) + "\n")
    else:
        validate_key(key)
    for name in ("Managed uploads", "Roomtone data", "Navidrome data"):
        path = items[name]
        if path.exists() and not path.is_dir():
            raise RuntimeError(f"{name} must be a directory: {path}")
        if not dry_run:
            path.mkdir(parents=True, exist_ok=True)


def init(_options):
    prepare_env()
    prepare(config())
    print("Roomtone files are ready. Edit the Compose environment before deployment if needed.")


def deployment_address(model):
    caddy = model["services"].get("caddy")
    if caddy is None:
        return "Open the HTTPS address configured in your reverse proxy."
    domain = caddy["environment"]["ROOMTONE_DOMAIN"]
    for port in caddy.get("ports", []):
        if port["target"] == 443 and port.get("protocol", "tcp") == "tcp" and port.get("published"):
            published = f":{port['published']}" if str(port["published"]) != "443" else ""
            return f"Open https://{domain}{published}"
    return "Open the HTTPS address configured for Caddy."


def deploy(options):
    if options.dry_run:
        if not (ROOT / ".env").exists() and not os.getenv("COMPOSE_ENV_FILES") and not os.getenv("COMPOSE_DISABLE_ENV_FILE"):
            os.environ["COMPOSE_ENV_FILES"] = str(ROOT / ".env.example")
    else:
        prepare_env()
    model = config()
    archives = check_package(ROOT, model["services"]["roomtone"]["image"], options.pull, options.mirror)
    if options.pull and model["services"]["roomtone"]["image"] == "roomtone:local":
        raise RuntimeError("Set ROOMTONE_IMAGE to a published tag in the Compose environment before using --pull.")
    items = paths(model)
    check_mounts(items, compose)
    if options.backup is not None:
        required = (items["Roomtone data"] / "roomtone.sqlite", items["Navidrome data"] / "navidrome.db",
                    items["Roomtone key"])
        for path in required:
            if not path.is_file():
                raise RuntimeError(f"--backup requires an existing installation. Missing {path}. "
                                   "Check your data paths or omit --backup on the first install.")
    prepare(model, dry_run=options.dry_run)
    if options.dry_run:
        preview(model, items, options.backup, compose)
        return
    if options.pull:
        try:
            compose("pull", "roomtone")
        except subprocess.CalledProcessError:
            if not archives:
                raise
            load_release_archive(archives, model["services"]["roomtone"]["image"])
    if options.backup is not None:
        subprocess.run([ROOT / "scripts/maintenance", "backup", "--dir", options.backup.resolve()], cwd=ROOT, check=True)
    owner = [ROOT / "scripts/setup-owner", "--reconcile"]
    if options.password_file is not None:
        owner.extend(["--password-file", options.password_file.resolve()])
    subprocess.run(owner, cwd=ROOT, check=True)
    mode = "--no-build" if options.pull else "--build"
    compose("up", "-d", mode, "--wait", "--wait-timeout", str(options.wait_timeout))
    print(deployment_address(model))


def doctor(_options):
    model = config()
    print(f"Compose project: {model['name']}", flush=True)
    valid = True
    for name, path in paths(model).items():
        try:
            if name == "Roomtone key":
                validate_key(path)
            elif not path.is_dir():
                raise RuntimeError(f"{name} does not exist: {path}")
            free = f" ({shutil.disk_usage(path).free / 1024**3:.2f} GiB free)" if name in ("Managed uploads", "Roomtone data", "Navidrome data") else ""
            print(f"OK  {name}: {path}{free}", flush=True)
        except (OSError, RuntimeError) as error:
            print(error, file=sys.stderr, flush=True)
            valid = False
    compose("ps", "--all")
    probe = compose("exec", "-T", "roomtone", "/roomtone", "probe", "http://127.0.0.1:8080/readyz", check=False)
    if probe.returncode:
        raise RuntimeError("Roomtone readiness check failed. Run docker compose logs --tail=100 roomtone navidrome.")
    print("OK  Roomtone can reach its database and the music service.", flush=True)
    build = compose("exec", "-T", "roomtone", "/roomtone", "version", check=False, capture=True)
    if build.returncode == 0:
        info = json.loads(build.stdout)
        print(f"Roomtone build: {info['version']} ({info['revision']})", flush=True)
    if "caddy" in model["services"]:
        proxy = compose("exec", "-T", "caddy", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:9180/healthz", check=False)
        if proxy.returncode:
            raise RuntimeError("Caddy upstream check failed. Run docker compose logs --tail=100 caddy.")
        print("OK  Caddy can reach Roomtone.")
    print(deployment_address(model))
    if not valid:
        raise RuntimeError("Correct the configuration paths listed above.")


def positive_int(value):
    number = int(value)
    if number <= 0:
        raise argparse.ArgumentTypeError("must be greater than zero")
    return number


def main(command):
    actions = {"init": init, "deploy": deploy, "doctor": doctor}
    parser = argparse.ArgumentParser(prog=f"./scripts/{command}", description=__doc__)
    if command == "deploy":
        parser.add_argument("--dry-run", action="store_true", help="inspect deployment without writing files or starting containers")
        parser.add_argument("--mirror", metavar="IMAGE", help="confirm a custom registry with the same tag or digest as the bundle")
        parser.add_argument("--pull", action="store_true", help="pull ROOMTONE_IMAGE instead of building Roomtone")
        parser.add_argument("--backup", type=Path, nargs="?", const=ROOT / "backups", metavar="DIR",
                            help="snapshot an existing installation before starting the new version (default directory: backups/)")
        parser.add_argument("--password-file", type=Path, help="read the first owner's password from a file")
        parser.add_argument("--wait-timeout", type=positive_int, default=120, metavar="SECONDS", help="health check timeout (default: 120)")
    options = parser.parse_args()
    try:
        actions[command](options)
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as error:
        parser.exit(1, f"{error}\n")
