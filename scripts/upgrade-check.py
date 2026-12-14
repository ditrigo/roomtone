"""Private fixture helper for scripts/test-upgrade."""
import importlib.util
import json
from pathlib import Path
import sys
import time

spec = importlib.util.spec_from_file_location("imports", Path(__file__).with_name("test-imports.py"))
imports = importlib.util.module_from_spec(spec)
spec.loader.exec_module(imports)

directory, version, action = sys.argv[1:]
directory = Path(directory)
state = directory / "check.json"
admin = imports.api.Client()
for retry in range(20):
    try:
        admin.login()
        break
    except OSError:
        if retry == 19:
            raise
        time.sleep(1)
assert admin.call("/admin/status")["build"]["version"] == version
if action == "seed":
    file = imports.tone(directory, "Upgrade")
    track = imports.verify(admin, admin.upload(file.name, file.read_bytes(), 201), file)
    track_id = track["id"]
    # Playback includes gain added asynchronously after the import finishes.
    deadline = time.monotonic() + 75
    while track.get("gainDb") is None:
        if time.monotonic() >= deadline:
            raise TimeoutError("Track analysis did not provide gainDb before backup")
        time.sleep(0.5)
        track = admin.call("/tracks/" + track_id)
    playlist = admin.call("/playlists", method="POST", body={"name": "Repeat", "ids": [track_id] * 2}, status=201)
    playback = admin.call("/playback", method="PUT", body={
        "tracks": [track, track], "index": 1, "positionMs": 1500, "repeat": "all",
        "shuffle": False, "revision": admin.call("/playback")["revision"]})
    settings = admin.call("/settings", method="PATCH", body={"crossfade": True})
    state.write_text(json.dumps([track_id, playlist["id"], playback, settings]))
track_id, playlist_id, playback, settings = json.loads(state.read_text())
actual = admin.call("/playback")
assert actual == playback, sorted(key for key in actual.keys() | playback.keys()
                                  if key not in actual or key not in playback or actual[key] != playback[key])
assert admin.call("/settings") == settings
assert [item["id"] for item in admin.call("/playlists/" + playlist_id)["tracks"]] == [track_id] * 2
assert admin.request(imports.api.root + "/media/" + track_id, binary=True)[0] == (directory / "Upgrade.flac").read_bytes()
print(f"{version} {action} passed with original media, repeated track, queue position and settings")
