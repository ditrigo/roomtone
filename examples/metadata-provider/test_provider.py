import json
import threading
import unittest
from urllib.error import HTTPError
from urllib.request import urlopen

from server import Provider, ThreadingHTTPServer


class ProviderTest(unittest.TestCase):
    def test_contract(self):
        with ThreadingHTTPServer(("127.0.0.1", 0), Provider) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            self.addCleanup(server.shutdown)

            def get(path):
                with urlopen(f"http://127.0.0.1:{server.server_port}/v1/{path}", timeout=2) as reply:
                    return json.load(reply)

            record, = get("search?kind=track&q=night&artist=Mara")
            self.assertEqual(record, get("records/track/night"))
            self.assertEqual([], get("search?kind=track&q=absent"))
            self.assertEqual(["night", "red"], [row["id"] for row in get("albums/glass/tracks")])
            with self.assertRaises(HTTPError) as missing:
                get("records/track/missing")
            self.assertEqual(404, missing.exception.code)
            missing.exception.close()


if __name__ == "__main__":
    unittest.main()
