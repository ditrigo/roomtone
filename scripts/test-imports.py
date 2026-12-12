#!/usr/bin/env python3
"""Exercise original upload, deduplication and indexing on the isolated stack."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import importlib.util
import os
from pathlib import Path
import subprocess
import tempfile
import time
from urllib.parse import quote
from uuid import uuid4

spec = importlib.util.spec_from_file_location("smoke", Path(__file__).with_name("api-smoke.py"))
api = importlib.util.module_from_spec(spec)
spec.loader.exec_module(api)


def tone(directory, title, *, noise=False):
    path = directory / (title + ".flac")
    source = "anoisesrc=sample_rate=192000:duration=240:seed=30" if noise else "sine=frequency=310:duration=4"
    subprocess.run(["ffmpeg", "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", source,
                    "-metadata", "title=" + title, "-metadata", "artist=Roomtone Fixture",
                    "-metadata", "album=Import fixture", str(path)], check=True)
    return path


def ready(admin, item):
    deadline = time.monotonic() + 65
    while time.monotonic() < deadline:
        status = admin.call("/imports/" + item["id"])
        if status["status"] == "ready":
            return status
        assert status["status"] == "indexing", status
        time.sleep(1)
    raise AssertionError(f'Import {item["id"]} did not reach ready')


def verify(admin, item, path):
    indexed = ready(admin, item)
    track = admin.call("/tracks/" + indexed["trackId"])
    assert track["title"] == path.stem
    assert any(t["id"] == track["id"] for t in admin.call("/search?q=" + quote(path.stem))["tracks"])
    audio = admin.request(api.root + "/media/" + track["id"], binary=True)[0]
    assert hashlib.sha256(audio).hexdigest() == item["id"] == hashlib.sha256(path.read_bytes()).hexdigest()
    return track


def main():
    admin = api.Client()
    admin.login()
    listener = api.Client()
    name = "roomtone-import-listener"
    if not any(item["name"] == name for item in admin.call("/admin/users")):
        admin.call("/admin/users", method="POST", body={"name": name, "role": "listener",
                   "password": api.password, "createAccount": True}, status=201)
    listener.login(name)
    listener.upload("denied.flac", b"x", 403)
    assert admin.upload("bad.exe", b"x", 415)["code"] == "unsupported_audio"
    assert admin.upload("bad.flac", b"fLaC" + bytes(400), 422)["code"] == "invalid_audio"
    with tempfile.TemporaryDirectory() as temp:
        directory = Path(temp)
        title = "Import " + uuid4().hex
        paths = [tone(directory, title + str(i)) for i in range(2)]

        def send(index):
            return admin.upload("same.flac", paths[index].read_bytes(), 201)

        with ThreadPoolExecutor(2) as pool:
            items = list(pool.map(send, [0, 1]))
        assert items[0]["id"] != items[1]["id"]
        same = tone(directory, title + "same")
        with ThreadPoolExecutor(2) as pool:
            twins = list(pool.map(lambda name: admin.upload(name, same.read_bytes(), (200, 201)),
                                  ["parallel-a.flac", "parallel-b.flac"]))
        assert twins[0]["id"] == twins[1]["id"] and sum(bool(row.get("duplicate")) for row in twins) == 1
        verify(admin, twins[0], same)
        for item, path in zip(items, paths, strict=True):
            duplicate = admin.upload("renamed.flac", path.read_bytes(), 200)
            assert duplicate["duplicate"] and duplicate["id"] == item["id"]
            track = verify(admin, item, path)
            assert listener.call("/tracks/" + track["id"])["title"] == path.stem

        if os.environ.get("ROOMTONE_TEST_SLOW_UPLOAD"):
            path = tone(directory, title + " slow", noise=True)
            import json
            started = time.monotonic()
            result = subprocess.run(["curl", "--silent", "--show-error", "--fail-with-body", "--max-time", "180",
                                     "--limit-rate", "2M", "--cacert", api.ca,
                                     "--config", "-", "-F", f"file=@{path}", api.base + api.root + "/imports"],
                                    input=f'header = "Authorization: Bearer {admin.token}"\nheader = "X-Roomtone-Client: android"\n',
                                    text=True, capture_output=True, check=True)
            elapsed = time.monotonic() - started
            assert elapsed > 25
            verify(admin, json.loads(result.stdout), path)
            print(f"Slow TLS upload and original playback passed ({path.stat().st_size:,} bytes in {elapsed:.1f}s).")
    listener.call("/session", method="DELETE", status=204)
    admin.call("/session", method="DELETE", status=204)
    print("Upload authorization, validation, parallel uploads, duplicate content, scanner, search and original bytes passed.")


if __name__ == "__main__":
    main()
