#!/usr/bin/env python3
"""Lay the poster of source films next to those of their TMDB candidates.

    posters.py OUTDIR [--status unresolved] [--provider P] [--title REGEX]
               [--id SOURCE_ID] [--add SOURCE_ID=TMDB_ID] [--search]
               [--sources-only]

--provider, --id and --add can be repeated. --search adds the TMDB results for
the source title, --add one film found another way. Films without a source
poster are only counted, unless --id names them.

--sources-only shows the source posters alone, twelve per sheet, to tell films
from events.

Writes OUTDIR/sheet-NN.jpg, one film per row with the source poster first, and
prints the same rows as text. Read-only: nothing is sent to the review routes.

Cinema posters go through the proxies of PROXY_FILE (default: tmp/proxies.txt
of the main checkout), which are never printed. Needs Python 3 and Pillow.
"""

import argparse
import hashlib
import io
import json
import os
import random
import re
import subprocess
import sys
import unicodedata
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[4]
TMDB_IMAGES = "https://image.tmdb.org/"
WIDTH, HEIGHT, LABEL, GAP = 180, 270, 40, 10
ROWS, COLUMNS, MAX_BYTES, PAGE = 5, 9, 15 * 2**20, 100
GRID = 6  # Posters per line with --sources-only, on two lines.


def admin(*args):
    """Run scripts/admin-api, which alone handles the token."""
    result = subprocess.run([ROOT / "scripts/admin-api", *map(str, args)], capture_output=True, text=True)
    if result.returncode:
        raise RuntimeError(f"admin-api {args[0]} failed: {result.stderr.splitlines()[0] if result.stderr else 'no output'}")
    return json.loads(result.stdout)


def proxy_urls():
    path = os.environ.get("PROXY_FILE")
    if not path:
        common = subprocess.run(["git", "-C", ROOT, "rev-parse", "--path-format=absolute", "--git-common-dir"],
                                capture_output=True, text=True, check=True).stdout.strip()
        path = Path(common).parent / "tmp/proxies.txt"
    try:
        lines = Path(path).read_text(encoding="utf-8").split()
    except OSError:
        sys.exit("proxy file not found: set PROXY_FILE")
    parts = [line.split(":") for line in lines]
    urls = [f"http://{p[2]}:{p[3]}@{p[0]}:{p[1]}" for p in parts if len(p) == 4]
    if not urls:
        sys.exit("no usable proxy (expected host:port:user:password)")
    return urls


def list_items(status):
    items, offset = {}, 0
    while True:
        page = admin("matches", status, PAGE, offset)["items"]
        for item in page:
            items[item["source_provider"], item["source_movie_id"]] = item
        if len(page) < PAGE:
            return list(items.values())
        offset += PAGE


def fetch(url, proxies, cache):
    """Return the image, or the reason there is none."""
    if not url:
        return "no poster"
    if not url.startswith("https://"):
        return "not HTTPS"
    path = cache / hashlib.sha256(url.encode()).hexdigest()
    direct = url.startswith(TMDB_IMAGES)
    pool = [None] * 2 if direct else random.sample(proxies, min(4, len(proxies)))
    for proxy in pool:
        try:
            if not path.exists():
                handler = urllib.request.ProxyHandler({"http": proxy, "https": proxy} if proxy else {})
                request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
                with urllib.request.build_opener(handler).open(request, timeout=12) as response:
                    data = response.read(MAX_BYTES + 1)
                if len(data) > MAX_BYTES:
                    return "too large"
                Image.open(io.BytesIO(data)).verify()
                path.write_bytes(data)
            image = Image.open(path).convert("RGB")
            image.thumbnail((WIDTH, HEIGHT))
            return image
        except Exception:  # The message could name the proxy.
            continue
    return "download failed"


def candidates(item, args):
    """The matcher's candidates, then --add and --search, without repeats."""
    ids = [c["id"] for c in item.get("candidates") or []]
    if item.get("current_match"):
        ids.insert(0, item["current_match"]["id"])
    ids += [int(tmdb) for source, tmdb in args.add if source == item["source_movie_id"]]
    if args.search:
        ids += [result["id"] for result in admin("search", item["source_title"][:200])["items"][:COLUMNS]]
    return list(dict.fromkeys(ids))


def details(tmdb_id):
    try:
        return admin("tmdb", tmdb_id)
    except RuntimeError:
        return {"id": tmdb_id, "title": "(details unavailable)"}


def minutes(value):
    return f"{value} min" if value else "? min"


def plain(text):
    """The default font has no accents."""
    text = unicodedata.normalize("NFKD", text.replace("œ", "oe").replace("Œ", "OE"))
    return "".join(c for c in text if not unicodedata.combining(c))[:25]


def source_label(item):
    return f"{item['row']}. {item['source_provider']} {minutes(item['source_runtime_minutes'])}"


def draw_sheet(rows, images, destination):
    """One line per film: its source poster, then those of its TMDB films."""
    lines = []
    for item, films in rows:
        cells = [(item.get("source_poster_url"), source_label(item), item["source_title"], "blue")]
        cells += [(film.get("poster_url"), f"{film['id']} {film.get('release_date', '')[:4]} {minutes(film.get('runtime_minutes'))}",
                   film["title"], "black") for film in films]
        lines.append(cells)
    draw_cells(lines, images, destination)


def draw_cells(lines, images, destination):
    columns = max(map(len, lines))
    sheet = Image.new("RGB", (columns * (WIDTH + GAP), len(lines) * (HEIGHT + LABEL + GAP)), "white")
    draw, font = ImageDraw.Draw(sheet), ImageFont.load_default(13)
    for line, cells in enumerate(lines):
        top = line * (HEIGHT + LABEL + GAP)
        for column, (url, first, second, color) in enumerate(cells):
            left, image = column * (WIDTH + GAP), images[url]
            if isinstance(image, str):
                draw.text((left + 10, top + HEIGHT // 2), image, fill="red", font=font)
            else:
                sheet.paste(image, (left, top))
            draw.text((left, top + HEIGHT + 2), f"{plain(first)}\n{plain(second)}", fill=color, font=font)
    sheet.save(destination, quality=88)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("outdir", type=Path)
    parser.add_argument("--status", default="unresolved", choices=["unresolved", "rejected", "matched", "non_film"])
    parser.add_argument("--provider", action="append", default=[])
    parser.add_argument("--title", type=lambda value: re.compile(value, re.IGNORECASE))
    parser.add_argument("--id", action="append", default=[])
    parser.add_argument("--add", action="append", default=[], type=lambda value: tuple(value.rsplit("=", 1)))
    parser.add_argument("--search", action="store_true")
    parser.add_argument("--sources-only", action="store_true")
    args = parser.parse_args()
    if args.sources_only and (args.add or args.search):
        parser.error("--sources-only shows no TMDB film: drop --add and --search")
    if any(len(pair) != 2 or not pair[1].isdigit() for pair in args.add):
        parser.error("--add expects SOURCE_ID=TMDB_ID")

    wanted = [item for item in list_items(args.status)
              if (not args.provider or item["source_provider"] in args.provider)
              and (not args.id or item["source_movie_id"] in args.id)
              and (not args.title or args.title.search(item["source_title"]))]
    items = [item for item in wanted if args.id or item.get("source_poster_url")]
    items.sort(key=lambda item: (item["source_title"].casefold(), item["source_provider"]))
    print(f"{len(items)} films, {len(wanted) - len(items)} left out without a source poster")
    if not items:
        return

    cache = args.outdir / "images"
    cache.mkdir(parents=True, exist_ok=True)
    proxies = proxy_urls()
    if args.sources_only:
        for number, item in enumerate(items, 1):
            item["row"] = number
        urls = {item.get("source_poster_url") for item in items}
        with ThreadPoolExecutor(8) as pool:
            images = dict(zip(urls, pool.map(lambda url: fetch(url, proxies, cache), urls)))
        for start in range(0, len(items), 2 * GRID):
            page = items[start:start + 2 * GRID]
            cells = [(item.get("source_poster_url"), source_label(item), item["source_title"], "blue") for item in page]
            sheet = args.outdir / f"sheet-{start // (2 * GRID) + 1:02d}.jpg"
            draw_cells([cells[i:i + GRID] for i in range(0, len(cells), GRID)], images, sheet)
            print(f"\n{sheet}")
            for item in page:
                print(f"{item['row']}. {item['source_provider']} {item['source_movie_id']} | {item['source_title']} | "
                      f"{minutes(item['source_runtime_minutes'])} | {item.get('source_detail_url', '')}")
        return
    with ThreadPoolExecutor(4) as pool:
        ids = list(pool.map(lambda item: candidates(item, args), items))
        films = dict(zip(unique := sorted({i for row in ids for i in row}), pool.map(details, unique)))
    rows = []
    for number, (item, row) in enumerate(zip(items, ids), 1):
        item["row"] = number
        rows.append((item, [films[i] for i in row][:COLUMNS]))
    urls = {item.get("source_poster_url") for item in items} | {film.get("poster_url") for _, row in rows for film in row}
    with ThreadPoolExecutor(8) as pool:
        images = dict(zip(urls, pool.map(lambda url: fetch(url, proxies, cache), urls)))

    for start in range(0, len(rows), ROWS):
        sheet = args.outdir / f"sheet-{start // ROWS + 1:02d}.jpg"
        draw_sheet(rows[start:start + ROWS], images, sheet)
        print(f"\n{sheet}")
        for item, row in rows[start:start + ROWS]:
            print(f"{item['row']}. {item['source_provider']} {item['source_movie_id']} | {item['source_title']} | "
                  f"{minutes(item['source_runtime_minutes'])} | {item.get('source_detail_url', '')}")
            for film in row:
                print(f"     {film['id']} {film['title']} ({film.get('original_title', '')}, "
                      f"{film.get('release_date', '?')}, {minutes(film.get('runtime_minutes'))})")


if __name__ == "__main__":
    main()
