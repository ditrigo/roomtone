#!/usr/bin/env python3
"""Package the corresponding Alpine source materials for a Roomtone OCI release."""

import argparse
import csv
import hashlib
import re
import shutil
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import urlopen

APORTS = "https://raw.githubusercontent.com/alpinelinux/aports"
DISTFILES = "https://distfiles.alpinelinux.org/distfiles"
NAME = re.compile(r"[A-Za-z0-9_][A-Za-z0-9_.+~-]*")
COMMIT = re.compile(r"[0-9a-f]{40}")
HASHES = re.compile(r'^sha512sums="([^"]*)"', re.MULTILINE)


def fetch(url, destination):
    for attempt in range(3):
        try:
            with urlopen(url, timeout=45) as response, destination.open("wb") as out:
                shutil.copyfileobj(response, out)
            return True
        except HTTPError as error:
            if error.code == 404:
                return False
            if error.code < 500 or attempt == 2:
                raise
        except (URLError, TimeoutError):
            if attempt == 2:
                raise
        time.sleep(attempt + 1)
    raise AssertionError("unreachable")


def package_sources(root, origin, commit, series):
    path = root / f"{origin}-{commit}"
    path.mkdir()
    recipe = path / "APKBUILD"
    for repository in ("main", "community", "testing"):
        upstream = f"{APORTS}/{commit}/{repository}/{origin}"
        if fetch(f"{upstream}/APKBUILD", recipe):
            break
    else:
        raise ValueError(f"Alpine recipe unavailable: {origin} at {commit}")
    recipe_text = recipe.read_text()
    checksums = HASHES.search(recipe_text)
    if checksums is None:
        raise ValueError(f"No declared SHA-512 source checksums in {origin} at {commit}")
    for line in checksums[1].splitlines():
        if not line.strip():
            continue
        checksum, name = line.split()
        if not re.fullmatch(r"[0-9a-f]{128}", checksum) or not NAME.fullmatch(name):
            raise ValueError(f"Unsupported checksum or filename in {origin} at {commit}")
        file = path / name
        for address in (upstream, f"{DISTFILES}/{series}", f"{DISTFILES}/edge"):
            if fetch(f"{address}/{quote(name)}", file):
                with file.open("rb") as source:
                    if hashlib.file_digest(source, "sha512").hexdigest() == checksum:
                        break
        else:
            raise ValueError(f"No matching source for {origin}/{name} at {commit}")
    (path / "recipe-url.txt").write_text(f"{upstream}/APKBUILD\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--series", required=True, help="Alpine series, for example v3.22")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("inventory", type=Path, nargs="+")
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+", args.series):
        parser.error("--series must use the form v3.22")
    if not args.output.name.endswith(".tar.gz"):
        parser.error("--output must end in .tar.gz")
    with tempfile.TemporaryDirectory(prefix="roomtone-audio-sources-") as temp:
        root = Path(temp) / "roomtone-audio-sources"
        root.mkdir()
        sources = set()
        for inventory in args.inventory:
            with inventory.open() as stream:
                rows = list(csv.DictReader(stream, delimiter="\t"))
            if not rows:
                raise ValueError(f"Empty package list: {inventory}")
            for row in rows:
                origin, commit = row["origin"], row["commit"]
                if not NAME.fullmatch(origin) or not COMMIT.fullmatch(commit):
                    raise ValueError(f"Invalid source entry in {inventory}")
                sources.add((origin, commit))
            shutil.copyfile(inventory, root / f"packages-{rows[0]['architecture']}.tsv")
        with ThreadPoolExecutor(max_workers=8) as pool:
            tasks = [pool.submit(package_sources, root, origin, commit, args.series) for origin, commit in sorted(sources)]
            errors = []
            for task in tasks:
                try:
                    task.result()
                except (OSError, ValueError) as error:
                    errors.append(str(error))
            if errors:
                parser.exit(1, "Could not package matching source:\n" + "\n".join(errors) + "\n")
        archive = args.output.resolve()
        archive.parent.mkdir(parents=True, exist_ok=True)
        shutil.make_archive(str(archive)[:-7], "gztar", root.parent, root.name)
        print(f"Packaged {len(sources)} Alpine source recipes and matching files in {archive}")


if __name__ == "__main__":
    main()
