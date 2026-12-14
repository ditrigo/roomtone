#!/usr/bin/env python3
"""Exercise the public Roomtone contract through the Compose HTTPS gateway."""
import http.cookiejar
import json
import os
from pathlib import Path
import ssl
import time
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import HTTPCookieProcessor, HTTPSHandler, Request, build_opener
from uuid import uuid4

base = os.environ.get("ROOMTONE_TEST_URL", "https://localhost:18443")
fixture = Path(os.environ.get("ROOMTONE_FIXTURE_DIR", ".local/integration"))
ca = os.environ.get("ROOMTONE_TEST_CA", str(fixture / "caddy-root.crt"))
password = os.environ.get("ROOMTONE_TEST_PASSWORD", "Roomtone-e2e-28!")
context = ssl.create_default_context(cafile=ca)
root = "/api/v1"


class Client:
    def __init__(self, kind="android"):
        self.kind = kind
        self.token = None
        self.jar = http.cookiejar.CookieJar()
        self.opener = build_opener(HTTPSHandler(context=context), HTTPCookieProcessor(self.jar))

    def request(self, path, *, method="GET", body=None, headers=None, status=200, binary=False):
        data = body if isinstance(body, bytes) else None if body is None else json.dumps(body).encode()
        auth = {"Authorization": f"Bearer {self.token}"} if self.token else {}
        request = Request(base + path, data=data, method=method, headers={
            "X-Roomtone-Client": self.kind,
            **({"Content-Type": "application/json"} if data is not None else {}),
            **auth, **(headers or {}),
        })
        try:
            response = self.opener.open(request, timeout=25)
        except HTTPError as err:
            response = err
        with response:
            payload = response.read()
            if response.code not in (status if isinstance(status, tuple) else (status,)):
                details = payload.decode(errors="replace")[:160] if not binary else ""
                raise AssertionError(f"{method} {path} returned {response.code}, expected {status}. {details}")
            content = payload if binary else json.loads(payload) if payload else None
            return content, response.headers

    def upload(self, name, payload, status):
        boundary = uuid4().hex
        prefix = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n'
                  'Content-Type: application/octet-stream\r\n\r\n').encode()
        raw = prefix + payload + f"\r\n--{boundary}--\r\n".encode()
        return self.call("/imports", method="POST", body=raw, status=status,
                         headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})

    def call(self, path, **args):
        return self.request(root + path, **args)[0]

    def login(self, username="roomtone-admin", status=201):
        suffix = "/native" if self.kind == "android" else ""
        reply, headers = self.request(root + "/session" + suffix, method="POST", status=status, body={
            "username": username, "password": password, "device": f"Smoke test {self.kind}",
        })
        if status != 201:
            return reply
        if self.kind == "android":
            self.token = reply["token"]
            assert headers.get("Set-Cookie") is None
        else:
            assert "token" not in reply
            cookie = headers["Set-Cookie"].lower()
            for expected in ("__host-roomtone_session=", "secure", "httponly", "samesite=strict", "path=/"):
                assert expected in cookie
        return reply


def verify_access(admin):
    assert admin.call("/session", status=401)["code"] == "unauthorized"
    assert admin.login()["user"]["role"] == "admin"
    browser = Client("web")
    browser.login()
    assert browser.call("/session")["session"]["current"]
    assert browser.call("/settings", method="PATCH", body={"scrobble": True}, headers={
        "Sec-Fetch-Site": "cross-site",
    }, status=403)["code"] == "forbidden"
    browser.call("/session", method="DELETE", status=204)
    browser.call("/session", status=401)

    username = "roomtone-listener"
    missing = f"missing-{uuid4().hex[:12]}"
    assert admin.call("/admin/users", method="POST", body={
        "name": missing, "role": "listener", "password": password,
    }, status=422)["code"] == "engine_user_invalid"
    users = admin.call("/admin/users")
    assert all(user["name"] != missing for user in users)
    if not any(user["name"] == username for user in users):
        account = {"name": username, "role": "listener", "password": password}
        result = admin.call("/admin/users", method="POST", body={**account, "createAccount": True}, status=(201, 409))
        if result.get("code") == "engine_user_exists":
            admin.call("/admin/users", method="POST", body=account, status=201)
        else:
            assert result.get("name") == username, result
    else:
        admin.call(f"/admin/users/{username}", method="PATCH", body={"enabled": True, "role": "listener"})
    assert admin.call("/admin/users/roomtone-admin", method="PATCH", body={"enabled": False}, status=409)["code"] == "last_admin"
    listener = Client()
    assert listener.login(username)["user"]["role"] == "listener"
    listener.call("/admin/users", status=403)
    return listener


def catalog_and_media(admin):
    for attempt in range(25):
        albums = admin.call("/albums?limit=2")
        if albums["items"]:
            break
        time.sleep(1)
    assert len(albums["items"]) == 2 and albums["hasMore"]
    following = admin.call("/albums?limit=2&offset=2")["items"]
    assert not {a["id"] for a in albums["items"]} & {a["id"] for a in following}
    artists = admin.call("/artists?limit=2")
    assert len(artists["items"]) == 2 and artists["hasMore"]
    artist = admin.call("/artists/" + artists["items"][0]["id"])
    assert artist["albums"]

    track = admin.call("/search?q=Night+Platform")["tracks"][0]
    assert track["title"] == "Night Platform"
    album = admin.call("/albums/" + track["albumId"])
    assert [song["title"] for song in album["tracks"]] == ["Night Platform", "Red Signal"]
    artwork = root + "/artwork/" + quote(track["artworkId"]) + "?size=96"
    art, headers = admin.request(artwork, binary=True)
    assert headers["Content-Type"].startswith("image/") and len(art) > 500
    unchanged, cached = admin.request(artwork, headers={"If-None-Match": headers["ETag"]}, binary=True, status=304)
    assert not unchanged and cached["ETag"] == headers["ETag"]
    media = root + "/media/" + track["id"]
    payload, response = admin.request(media, headers={"Range": "bytes=0-15"}, binary=True, status=206)
    assert response["Content-Range"].startswith("bytes 0-15/") and payload[:4] == b"fLaC" and len(payload) == 16
    incompatible, response = admin.request(media + "?format=mp3", binary=True)
    assert response["Content-Type"] == "audio/mpeg" and len(incompatible) > 10_000
    chunks, response = admin.request(media + "?format=mp3", headers={"Range": "bytes=700-719"}, binary=True, status=206)
    assert chunks == incompatible[700:720]
    economy, response = admin.request(media + "?format=mp3&bitrate=96", binary=True)
    assert response["Content-Type"] == "audio/mpeg" and 10_000 < len(economy) < len(incompatible)
    slice96, _ = admin.request(media + "?format=mp3&bitrate=96", headers={"Range": "bytes=700-719"}, binary=True, status=206)
    assert slice96 == economy[700:720]
    admin.request(media + "?format=mp3&bitrate=128", status=400)
    _, response = admin.request(media, headers={"Range": "bytes=99999999999-"}, status=416)
    assert response["Content-Range"].startswith("bytes */")
    for title, expected in (("Open Water", "audio/mp4"), ("Copper Wires", "audio/ogg"), ("Red Signal", "audio/mpeg")):
        item = admin.call("/search?q=" + quote(title))["tracks"][0]
        _, headers = admin.request(root + "/media/" + item["id"], headers={"Range": "bytes=0-255"}, binary=True, status=206)
        assert headers["Content-Type"].split(";")[0] == expected, (title, headers["Content-Type"])
    return album


def collections(admin, listener, album):
    first, second = album["tracks"]
    path = "/favorites/tracks/" + first["id"]
    listener.call(path, method="DELETE", status=204)
    admin.call(path, method="PUT", status=204)
    assert any(t["id"] == first["id"] for t in admin.call("/favorites")["tracks"])
    assert not any(t["id"] == first["id"] for t in listener.call("/favorites")["tracks"])

    playlist = admin.call("/playlists", method="POST", body={"name": f"API fixture {uuid4().hex[:10]}", "ids": [first["id"]]}, status=201)
    path = "/playlists/" + playlist["id"]
    try:
        assert playlist["editable"]
        foreign_ids = {it["id"] for it in listener.call("/playlists")}
        assert playlist["id"] not in foreign_ids, "a private playlist appeared for another account"
        admin.call(path + "/tracks", method="POST", body={"ids": [second["id"]]}, status=204)
        admin.call(path + "/tracks", method="PUT", body={"ids": [], "revision": playlist["revision"]}, status=409)
        fresh = admin.call(path)
        reordered = admin.call(path + "/tracks", method="PUT", body={"ids": [second["id"], first["id"]], "revision": fresh["revision"]})
        assert [s["id"] for s in reordered["tracks"]] == [second["id"], first["id"]]
        one = admin.call(path + "/tracks", method="PUT", body={"ids": [first["id"]], "revision": reordered["revision"]})
        cleared = admin.call(path + "/tracks", method="PUT", body={"ids": [], "revision": one["revision"]})
        assert cleared["tracks"] == [] and cleared["trackCount"] == 0
        reread = admin.call(path)
        # Navidrome regenerates the playlist artwork asynchronously after changes to its tracks.
        reread.pop("artworkId", None)
        cleared.pop("artworkId", None)
        assert reread == cleared, "cleared playlist state changed on reread"
        admin.call(path + "/tracks", method="PUT", body={"ids": [first["id"]], "revision": one["revision"]}, status=409)
    finally:
        admin.call(path, method="DELETE", status=204)


def long_queue(admin, album):
    browser = Client("web")
    browser.login()
    before = admin.call("/playback")
    tracks = album["tracks"] * 5000

    def without_measurements(queue):
        # The background analyzer can publish per-track gain while the queue is being written.
        return [{key: value for key, value in track.items() if key != "gainDb"} for track in queue]

    try:
        full = {
            "revision": before["revision"], "tracks": tracks, "index": 1199,
            "positionMs": 0, "repeat": "all", "shuffle": False,
        }
        write_start = time.perf_counter()
        stored = admin.call("/playback", method="PUT", body=full)
        write_ms = (time.perf_counter() - write_start) * 1000
        assert without_measurements(stored["tracks"]) == without_measurements(tracks)
        cursor = {"revision": stored["revision"], "index": 1200, "positionMs": 741, "repeat": "all", "shuffle": True}
        update_start = time.perf_counter()
        update = browser.call("/playback", method="PATCH", body=cursor)
        update_ms = (time.perf_counter() - update_start) * 1000
        assert "tracks" not in update and update["revision"] == stored["revision"] + 1
        assert update["positionMs"] == 741 and update["index"] == 1200 and update["shuffle"]
        second = admin.call("/playback?revision=" + str(stored["revision"]))
        assert {**second, "tracks": without_measurements(second["tracks"])} == {**update, "tracks": without_measurements(tracks)}
        admin.call("/playback?revision=" + str(update["revision"]), status=204)
        conflict = admin.call("/playback", method="PATCH", body=cursor, status=409)
        conflicting = conflict["playback"]
        assert {**conflicting, "tracks": without_measurements(conflicting["tracks"])} == {**second, "tracks": without_measurements(second["tracks"])}
        print(f"10,000-track queue: full write {len(json.dumps(full)):,} B / {write_ms:.1f} ms, "
              f"position update {len(json.dumps(cursor))} B / {update_ms:.1f} ms.")
    finally:
        current = admin.call("/playback")
        restored = {key: before[key] for key in ("tracks", "index", "positionMs", "repeat", "shuffle")}
        admin.call("/playback", method="PUT", body={**restored, "revision": current["revision"]})
        browser.call("/session", method="DELETE", status=204)


def long_playlist(admin, album):
    ids = [track["id"] for track in album["tracks"]] * 5000
    playlist = admin.call("/playlists", method="POST", status=201, body={
        "name": f"Long fixture {uuid4().hex[:10]}", "ids": ids,
    })
    path = "/playlists/" + playlist["id"]
    try:
        assert [track["id"] for track in playlist["tracks"]] == ids
        reversed_ids = list(reversed(ids))
        reordered = admin.call(path + "/tracks", method="PUT", body={
            "ids": reversed_ids, "revision": playlist["revision"],
        })
        assert [track["id"] for track in reordered["tracks"]] == reversed_ids
        cleared = admin.call(path + "/tracks", method="PUT", body={"ids": [], "revision": reordered["revision"]})
        assert cleared["trackCount"] == 0 and cleared["tracks"] == []
        admin.call(path + "/tracks", method="POST", status=204, body={"ids": ids})
        assert [track["id"] for track in admin.call(path)["tracks"]] == ids
        print("10,000-entry Navidrome playlist: create, replace, clear, append and reread passed.")
    finally:
        admin.call(path, method="DELETE", status=204)


def playback_and_history(admin, album, listener):
    current = admin.call("/playback")
    state = {
        "revision": current["revision"], "tracks": album["tracks"], "index": 0,
        "positionMs": 3025, "repeat": "all", "shuffle": False,
    }
    saved = admin.call("/playback", method="PUT", body=state)
    assert saved["revision"] == state["revision"] + 1
    conflict = admin.call("/playback", method="PUT", body=state, status=409)
    assert conflict["playback"]["positionMs"] == 3025
    assert listener.call("/playback")["tracks"] == []
    before = admin.call("/stats?days=7")
    event = {"trackId": album["tracks"][0]["id"], "listenedMs": 12_500, "playedAt": time.time_ns() // 1_000_000}
    route = "/history/" + str(uuid4())
    admin.call(route, method="PUT", body=event, status=204)
    admin.call(route, method="PUT", body={**event, "listenedMs": 14_300}, status=204)
    assert admin.call("/history?limit=3")["items"][0]["listenedMs"] == 14_300
    stats = admin.call("/stats?days=7")
    assert len(stats["daily"]) == 7 and stats["plays"] == before["plays"] + 1
    assert stats["listenedMs"] == before["listenedMs"] + 14_300
    assert listener.call("/stats?days=7")["plays"] == 0
    admin.call("/settings", method="PATCH", body={"streamQuality": "compatible"})
    assert admin.call("/settings")["streamQuality"] == "compatible"
    admin.call("/settings", method="PATCH", body={"streamQuality": "original"})


def quality_profiles(admin, listener):
    profile = {"wifiQuality": "compatible", "mobileQuality": "economy", "downloadQuality": "original"}
    original = admin.call("/settings")
    try:
        settings = admin.call("/settings", method="PATCH", body=profile)
        assert all(settings[key] == value for key, value in profile.items())
        settings = admin.call("/settings", method="PATCH", body={"downloadQuality": "compatible"})
        expected = {**profile, "downloadQuality": "compatible"}
        assert all(settings[key] == value for key, value in expected.items())
        admin.call("/settings", method="PATCH", body={"wifiQuality": "flac"}, status=400)
        assert admin.call("/settings") == settings
        assert listener.call("/settings")["mobileQuality"] == "original"
    finally:
        admin.call("/settings", method="PATCH", body={key: original[key] for key in profile})


def main():
    admin = Client()
    assert admin.request("/readyz")[0] == {"status": "ok"}
    home, _ = admin.request("/", binary=True)
    assert b'href="/favicon.ico"' in home
    icon, headers = admin.request("/favicon.ico", binary=True)
    assert icon.startswith(b"\x00\x00\x01\x00") and headers.get_content_type() in (
        "image/x-icon", "image/vnd.microsoft.icon",
    )
    _, headers = admin.request("/roomtone.svg", binary=True)
    assert headers.get_content_type() == "image/svg+xml"
    listener = verify_access(admin)
    try:
        album = catalog_and_media(admin)
        collections(admin, listener, album)
        long_playlist(admin, album)
        long_queue(admin, album)
        playback_and_history(admin, album, listener)
        quality_profiles(admin, listener)
    finally:
        admin.call("/admin/users/roomtone-listener", method="PATCH", body={"enabled": False})
        listener.call("/session", status=401)
        admin.call("/session", method="DELETE", status=204)
    print("Trusted HTTPS, sessions, access isolation, catalog, artwork, byte ranges, playlists, sync and stats passed.")


if __name__ == "__main__":
    main()
