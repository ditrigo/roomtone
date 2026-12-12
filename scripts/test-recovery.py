#!/usr/bin/env python3
"""Verify a snapshot in a separate Compose project and reuse its original TLS trust."""
import base64
import hashlib
import http.client
import importlib.util
import os
from pathlib import Path
import subprocess
import tempfile
import time
from urllib.error import URLError
from urllib.parse import urlparse
from uuid import uuid4

root = Path(__file__).resolve().parents[1]
fixture = Path(os.environ.get("ROOMTONE_FIXTURE_DIR", root / ".local/integration")).resolve()
project = os.environ.get("ROOMTONE_TEST_PROJECT", "roomtone-integration")
compose_files = f"{root / 'compose.yaml'}:{root / 'infra/compose.test.yaml'}"

spec = importlib.util.spec_from_file_location("api_smoke", root / "scripts/api-smoke.py")
api = importlib.util.module_from_spec(spec)
spec.loader.exec_module(api)

spec = importlib.util.spec_from_file_location("import_checks", root / "scripts/test-imports.py")
imports = importlib.util.module_from_spec(spec)
spec.loader.exec_module(imports)

cover = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGPQqUwGAAHdAQko+sSIAAAAAElFTkSuQmCC")
source = os.environ | {
    "COMPOSE_FILE": compose_files,
    "COMPOSE_PROJECT_NAME": project,
    "COMPOSE_ENV_FILES": str(fixture / "compose.env"),
}


def run(*args, env):
    subprocess.run(args, cwd=root, env=env, check=True)


def restore(directory, original, playlist, playback, original_file, imported, history_id, settings):
    empty_music = directory / "external"
    empty_music.mkdir()
    config = directory / "restore.env"
    config.write_text("\n".join([
        "ROOMTONE_ADMIN=roomtone-admin",
        "ROOMTONE_DOMAIN=localhost",
        "ROOMTONE_BIND=127.0.0.1",
        "ROOMTONE_HTTP_PORT=19580",
        "ROOMTONE_HTTPS_PORT=19543",
        "ROOMTONE_TEST_ANDROID_PORT=19581",
        "ROOMTONE_TEST_EDGE_SUBNET=10.233.44.0/24",
        "ROOMTONE_TEST_APP_SUBNET=10.233.45.0/24",
        "ROOMTONE_TEST_MUSIC_SUBNET=10.233.46.0/24",
        f"ROOMTONE_UID={os.getuid()}",
        f"ROOMTONE_GID={os.getgid()}",
        f"MUSIC_DIR={empty_music}",
        f"MANAGED_MUSIC_DIR={directory / 'originals'}",
        f"ROOMTONE_DATA_DIR={directory / 'roomtone'}",
        f"NAVIDROME_DATA_DIR={directory / 'navidrome'}",
        f"ROOMTONE_KEY_FILE={directory / 'key'}",
        f"ROOMTONE_IMAGE={project}:local",
        "",
    ]))
    env = os.environ | {
        "COMPOSE_FILE": compose_files,
        "COMPOSE_PROJECT_NAME": project + "-restore",
        "COMPOSE_ENV_FILES": str(config),
    }

    # An exported source-fixture value takes precedence over Compose env files.
    for name in ("ROOMTONE_TEST_ANDROID_PORT", "ROOMTONE_TEST_EDGE_SUBNET",
                 "ROOMTONE_TEST_APP_SUBNET", "ROOMTONE_TEST_MUSIC_SUBNET"):
        env.pop(name, None)

    # Keep a multipart upload in flight across the coordinated stop.
    parsed = urlparse(api.base)
    connection = http.client.HTTPSConnection(parsed.hostname, parsed.port, context=api.context, timeout=30)
    connection.putrequest("POST", api.root + "/imports")
    for key, value in {"Authorization": "Bearer " + original.token, "X-Roomtone-Client": "android",
                       "Content-Type": "multipart/form-data; boundary=unfinished",
                       "Content-Length": "1048576"}.items():
        connection.putheader(key, value)
    connection.endheaders()
    connection.send(b'--unfinished\r\nContent-Disposition: form-data; name="file"; filename="unfinished.flac"\r\n\r\n' + bytes(65536))
    try:
        for attempt in range(60):
            if list((fixture / "imports" / ".staging").glob("upload-*")):
                break
            time.sleep(.1)
        else:
            raise AssertionError("In-flight upload never reached staging")
        run("./scripts/maintenance", "backup", "--dir", str(directory), env=source)
    finally:
        connection.close()
    archive, = directory.glob("roomtone-*.tar.gz")
    run("./scripts/maintenance", "verify", str(archive), env=source)
    try:
        run("./scripts/maintenance", "restore", str(archive), env=env)
        run("docker", "compose", "up", "-d", "--no-build", "--wait", env=env)
        identity = api.Client()
        identity.token = original.token
        before = api.base
        try:
            api.base = "https://localhost:19543"
            for attempt in range(25):
                try:
                    assert identity.request("/readyz")[0] == {"status": "ok"}
                    break
                except URLError:
                    if attempt == 24:
                        raise
                    time.sleep(1)
            assert identity.call("/session")["user"]["name"] == "roomtone-admin"
            restored_playback = identity.call("/playback")
            assert restored_playback == playback, (restored_playback, playback)
            restored = identity.call("/playlists/" + playlist["id"])
            assert restored["name"] == playlist["name"] and restored["trackCount"] == playlist["trackCount"]
            audio = identity.request(
                api.root + "/media/" + restored["tracks"][0]["id"],
                status=206, headers={"Range": "bytes=0-3"}, binary=True,
            )[0]
            assert audio == b"fLaC"
            expected_hash = hashlib.sha256(original_file.read_bytes()).hexdigest()
            files = list((directory / 'originals').rglob(original_file.name))
            assert len(files) == 1 and hashlib.sha256(files[0].read_bytes()).hexdigest() == expected_hash
            assert not list((directory / "originals" / ".staging").glob("upload-*"))
            assert not any((directory / 'external').iterdir())
            assert identity.call("/imports/" + imported["id"])["trackId"] == restored["tracks"][0]["id"]
            assert identity.call("/settings") == settings
            assert history_id in {row["playId"] for row in identity.call("/history?limit=10")["items"]}
            track = next(t for t in identity.call("/search?q=" + original_file.stem)["tracks"] if t["id"] == imported["trackId"])
            assert track["year"] == 1997
            assert identity.request(api.root + "/artwork/" + track["artworkId"] + "?size=96", binary=True)[0] == cover
            media = identity.request(api.root + "/media/" + track["id"], binary=True)[0]
            assert hashlib.sha256(media).hexdigest() == expected_hash
        finally:
            api.base = before
        run("npm", "--prefix", "apps/web", "run", "test:e2e", "--", "recovery.spec.ts",
            "--output=" + str(directory / "browser-check"), env=env | {
                "ROOMTONE_TEST_URL": "https://localhost:19543",
                "ROOMTONE_RECOVERY_TITLE": original_file.stem,
            })
    except Exception:
        subprocess.run(["docker", "compose", "logs", "--tail", "80"], cwd=root, env=env, check=False)
        raise
    finally:
        run("docker", "compose", "down", "--volumes", env=env)


def main():
    admin = api.Client()
    admin.login()
    with tempfile.TemporaryDirectory(prefix="recovery-", dir=fixture.parent) as tmp:
        directory = Path(tmp)
        asset = imports.tone(directory, "Recovery" + uuid4().hex)
        record = admin.upload(asset.name, asset.read_bytes(), 201)
        record = imports.ready(admin, record)
        track = admin.call("/tracks/" + record["trackId"])
        admin.call("/tracks/" + track["id"] + "/metadata", method="PUT", body={"year": 1997}, status=204)
        admin.call("/tracks/" + track["id"] + "/artwork", method="PUT", body=cover,
                   headers={"Content-Type": "image/png"}, status=204)
        play = admin.call("/playback")
        # Save this track at a known position in the snapshot.
        backup_play = admin.call("/playback", method="PUT", body={"tracks": [track], "index": 0, "positionMs": 1500,
            "repeat": "all", "shuffle": False, "revision": play["revision"]})
        assert backup_play == admin.call("/playback") and backup_play["tracks"][0]["year"] == 1997
        playlist = admin.call("/playlists", method="POST", body={"name": "Recovery " + uuid4().hex, "ids": [track["id"]]}, status=201)
        event_id = str(uuid4())
        admin.call("/history/" + event_id, method="PUT", body={"trackId": track["id"], "listenedMs": 3200,
            "playedAt": time.time_ns() // 1_000_000}, status=204)
        try:
            restore(directory, admin, playlist, backup_play, asset, record, event_id, admin.call("/settings"))
        finally:
            admin.call("/playlists/" + playlist["id"], method="DELETE", status=204)
            current = admin.call("/playback")
            admin.call("/playback", method="PUT", body={**{key: play[key] for key in ("tracks", "index", "positionMs", "repeat", "shuffle")},
                                                       "revision": current["revision"]})
            admin.call("/session", method="DELETE", status=204)
    print("Fresh restore passed: TLS, session, managed original SHA-256, playback, playlist, queue, history, metadata and settings.")


if __name__ == "__main__":
    main()
