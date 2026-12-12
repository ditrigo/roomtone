"""Small, offline metadata service for the Roomtone v1 provider contract."""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

CATALOG = [
    dict(resource="artist", id="mara", title="Mara Vale"),
    dict(resource="album", id="glass", title="Glass Transit", artist="Mara Vale", date="2025"),
    dict(resource="track", id="night", title="Night Platform", artist="Mara Vale", album="Glass Transit", genre="Ambient"),
    dict(resource="track", id="red", title="Red Signal", artist="Mara Vale", album="Glass Transit", genre="Ambient"),
]


class Provider(BaseHTTPRequestHandler):
    def log_message(self, *args):
        # A request URL can include private library searches.
        pass

    def send_json(self, data, status=200):
        body = json.dumps(data).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        url = urlsplit(self.path)
        match url.path.split("/"):
            case ["", "v1", "search"]:
                params = parse_qs(url.query)
                kind = params.get("kind", [""])[0]
                text = params.get("q", [""])[0].strip().casefold()
                artist = params.get("artist", [""])[0].casefold()
                if kind not in ("artist", "track", "album") or not 1 <= len(text) <= 200 or len(artist) > 200:
                    return self.send_json(None, 400)
                return self.send_json([item for item in CATALOG if item["resource"] == kind
                                       and text in item["title"].casefold()
                                       and artist in item.get("artist", "").casefold()])
            case ["", "v1", "records", kind, identifier]:
                for item in CATALOG:
                    if (item["resource"], item["id"]) == (kind, identifier):
                        return self.send_json(item)
            case ["", "v1", "albums", "glass", "tracks"]:
                return self.send_json([item for item in CATALOG if item.get("album") == "Glass Transit"])
        self.send_json(None, 404)


if __name__ == "__main__":
    with ThreadingHTTPServer(("", 8081), Provider) as server:
        server.serve_forever()
