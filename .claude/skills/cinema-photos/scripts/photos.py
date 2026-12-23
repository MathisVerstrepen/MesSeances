#!/usr/bin/env python3
"""Download, check and file the cinema photos listed in a selection file.

    photos.py download SELECTION.json WORKDIR
    photos.py prepare SELECTION.json WORKDIR COLLECTION --chain MK2 [--replace]

SELECTION.json is a list with one entry per photo:

    {"number": 1, "slug": "mk2-bastille", "cinema": "MK2 Bastille",
     "address": "4 boulevard Beaumarchais, 75011 Paris",
     "image_url": "https://lh3.googleusercontent.com/...=s0",
     "maps_url": "https://www.google.com/maps?cid=...",
     "credit": "...", "date": "2019-05", "top": 0.03}

number follows the order of the admin page. top is the top of a 16:9 crop, as a
fraction of the source height; leave it out to keep the framing. An entry with
"alternate": true is downloaded for comparison and never filed.

download saves WORKDIR/originals/NN (NN-alt1... for alternates) and keeps a file
already there, so a photo from another source can be put in by hand. prepare
writes nothing unless every photo passes.
"""

import argparse
import codecs
import csv
import datetime
import io
import json
import re
import sys
import unicodedata
import urllib.request
from pathlib import Path

from PIL import Image, ImageDraw, ImageOps

FIELDS = ["chain", "number", "cinema", "address", "file", "width", "height",
          "photo_credit", "photo_date", "google_maps_url", "image_url", "retrieved_date"]
IMAGE_HOST = "https://lh3.googleusercontent.com/"
MAX_EDGE, MIN_WIDTH, MAX_BYTES, MIN_RATIO = 2720, 1800, 5 * 2**20, 1.49
BACKGROUND, LABEL = (30, 30, 30), (255, 255, 0)


def load_selection(path):
    """Read the entries and name each one's original: NN, or NN-altK."""
    entries = json.loads(path.read_text(encoding="utf-8"))
    numbers, alternates = set(), {}
    for entry in entries:
        number = int(entry["number"])
        if entry.get("alternate"):
            alternates[number] = alternates.get(number, 0) + 1
            entry["key"] = f"{number:02d}-alt{alternates[number]}"
        elif number in numbers:
            sys.exit(f"number {number} is listed twice: mark the extra entry as alternate")
        else:
            numbers.add(number)
            entry["key"] = f"{number:02d}"
        if not re.fullmatch(r"[a-z0-9]+(-[a-z0-9]+)*", entry["slug"]):
            sys.exit(f"{entry['key']}: the slug must be lowercase words joined by hyphens")
    return entries


def open_upright(source):
    return ImageOps.exif_transpose(Image.open(source))


def save_sheet(cells, destination):
    """Lay equally sized cells out four per row."""
    if not cells:
        return
    width, height = cells[0].size
    sheet = Image.new("RGB", (4 * width, -(-len(cells) // 4) * height), BACKGROUND)
    for index, cell in enumerate(cells):
        sheet.paste(cell, (index % 4 * width, index // 4 * height))
    sheet.save(destination, quality=88)


def review_cell(entry, image):
    """A thumbnail with a ruler in tenths of its height, to choose the crop."""
    thumbnail = image.convert("RGB")
    thumbnail.thumbnail((440, 440))
    cell = Image.new("RGB", (450, 470), BACKGROUND)
    cell.paste(thumbnail, (5, 25))
    draw = ImageDraw.Draw(cell)
    draw.text((5, 5), f"{entry['key']} {entry['slug']}", fill=LABEL)
    for tenth in range(1, 10):
        y = 25 + thumbnail.height * tenth // 10
        draw.line([(0, y), (12, y)], fill=(255, 0, 0))
        draw.text((14, y - 5), str(tenth), fill=(255, 80, 80))
    return cell


def download(args):
    originals = args.workdir / "originals"
    originals.mkdir(parents=True, exist_ok=True)
    cells, failed = [], 0
    for entry in load_selection(args.selection):
        path = originals / entry["key"]
        try:
            if not path.exists():
                url = entry["image_url"]
                if not url.startswith(IMAGE_HOST):
                    raise ValueError(f"not a {IMAGE_HOST} URL: save the file as {path} by hand")
                with urllib.request.urlopen(url, timeout=60) as response:
                    data = response.read()
                Image.open(io.BytesIO(data)).verify()
                path.write_bytes(data)
            image = open_upright(path)
        except (OSError, ValueError, KeyError) as error:
            failed += 1
            print(entry["key"], entry["slug"], "FAILED", repr(error))
            continue
        print(entry["key"], entry["slug"], f"{image.width}x{image.height}", f"{path.stat().st_size // 1024} KB")
        cells.append(review_cell(entry, image))
    save_sheet(cells, args.workdir / "review.jpg")
    if failed:
        sys.exit(f"{failed} photo(s) missing")


def frame(entry, path):
    """Return the bytes to file: the original when nothing has to change."""
    source = Image.open(path)
    image = ImageOps.exif_transpose(source)
    width, height = image.size
    top = entry.get("top")
    if (top is None and source.format == "JPEG" and max(width, height) <= MAX_EDGE
            and path.stat().st_size < MAX_BYTES):
        return path.read_bytes()
    picture = image.convert("RGB")
    if top is not None:
        crop_height = round(width * 9 / 16)
        if not 0 <= top <= 1 or crop_height > height:
            raise ValueError("top needs a value from 0 to 1 and a source taller than 16:9")
        offset = min(round(top * height), height - crop_height)
        picture = picture.crop((0, offset, width, offset + crop_height))
    if picture.width > MAX_EDGE:
        size = (MAX_EDGE, round(picture.height * MAX_EDGE / picture.width))
        picture = picture.resize(size, Image.LANCZOS)
    output = io.BytesIO()
    picture.save(output, "JPEG", quality=90, icc_profile=image.info.get("icc_profile"))
    return output.getvalue()


def measure(data):
    """Refuse a file that the cinema page or the upload would not take well."""
    width, height = open_upright(io.BytesIO(data)).size
    if width < MIN_WIDTH:
        raise ValueError(f"{width} px wide, {MIN_WIDTH} needed: find a larger source")
    if width / height < MIN_RATIO:
        raise ValueError(f"{width}x{height} is narrower than 3:2: set top")
    if max(width, height) > MAX_EDGE or len(data) >= MAX_BYTES:
        raise ValueError(f"{width}x{height}, {len(data)} bytes: too large")
    return width, height


def contact_cell(record, data):
    """A thumbnail with the band the desktop header shows (3.6:1)."""
    thumbnail = open_upright(io.BytesIO(data)).convert("RGB")
    thumbnail.thumbnail((440, 250))
    cell = Image.new("RGB", (450, 270), BACKGROUND)
    cell.paste(thumbnail, (5, 20))
    draw = ImageDraw.Draw(cell)
    name = Path(record["file"]).stem
    draw.text((5, 4), f"{name} {record['width']}x{record['height']}", fill=LABEL)
    band = thumbnail.width / 3.6
    top = 20 + max(thumbnail.height - band, 0) * 0.4
    for y in (top, top + band):
        draw.line([(5, y), (5 + thumbnail.width, y)], fill=(0, 255, 0))
    return cell


def record_key(record):
    return record["chain"], int(record["number"])


def upsert(records, updates):
    """Replace records of the same chain and number in place, then add the others."""
    pending = {record_key(record): record for record in updates}
    merged = [pending.pop(record_key(record), record) for record in records]
    return merged + list(pending.values())


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8-sig")) if path.exists() else []


def csv_bytes(path, updates):
    """The CSV with updates, keeping its columns, byte order mark and line endings."""
    raw = path.read_bytes() if path.exists() else codecs.BOM_UTF8
    reader = csv.DictReader(io.StringIO(raw.decode("utf-8-sig"), newline=""))
    fields = reader.fieldnames or FIELDS
    output = io.StringIO()
    writer = csv.DictWriter(output, fieldnames=fields, lineterminator="\r\n" if b"\r\n" in raw else "\n")
    writer.writeheader()
    writer.writerows(upsert(list(reader), updates))
    bom = codecs.BOM_UTF8 if raw.startswith(codecs.BOM_UTF8) else b""
    return bom + output.getvalue().encode("utf-8")


def prepare(args):
    folder = args.folder or re.sub(r"[^a-z0-9]+", "-", unicodedata.normalize("NFKD", args.chain)
                                   .encode("ascii", "ignore").decode().lower()).strip("-")
    images, reference = args.collection / "images", args.collection / "reference"
    records = read_json(reference / "sources.json")
    filed = {record_key(record): record for record in records}
    planned, problems = [], []
    for entry in load_selection(args.selection):
        if entry.get("alternate"):
            continue
        number = int(entry["number"])
        first = (number - 1) // 20 * 20 + 1
        relative = f"{folder}/{first}-{first + 19}/{number:02d}-{entry['slug']}.jpg"
        old = filed.get((args.chain, number))
        if not args.replace and (old or (images / relative).exists()):
            problems.append(f"{entry['key']}: {args.chain} {number} is already filed, pass --replace to redo it")
            continue
        try:
            data = frame(entry, args.workdir / "originals" / entry["key"])
            width, height = measure(data)
            same_source = old and old["image_url"] == entry["image_url"]
            record = dict(
                chain=args.chain, number=number, cinema=entry["cinema"], address=entry["address"],
                file=relative, width=width, height=height,
                photo_credit=entry.get("credit", ""), photo_date=entry.get("date", ""),
                google_maps_url=entry.get("maps_url", ""), image_url=entry["image_url"],
                retrieved_date=old["retrieved_date"] if same_source else datetime.date.today().isoformat(),
            )
        except (OSError, ValueError, KeyError) as error:
            problems.append(f"{entry['key']} {entry['slug']}: {error!r}")
            continue
        planned.append((record, data, old))
    if problems:
        sys.exit("\n".join(["nothing written:", *problems]))

    updates = [record for record, _, _ in planned]
    table = csv_bytes(reference / "sources.csv", updates)
    for record, data, old in planned:
        path = images / record["file"]
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        if old and old["file"] != record["file"]:
            print("renamed, the previous file is still at", images / old["file"])
    reference.mkdir(parents=True, exist_ok=True)
    (reference / "sources.csv").write_bytes(table)
    merged = json.dumps(upsert(records, updates), ensure_ascii=False, indent=2)
    target = reference / "sources.json"
    bom = target.exists() and target.read_bytes().startswith(codecs.BOM_UTF8)
    target.write_text(merged + "\n", encoding="utf-8-sig" if bom else "utf-8")
    save_sheet([contact_cell(record, data) for record, data, _ in planned], args.workdir / "contact-sheet.jpg")
    print(f"{len(planned)} photo(s) filed under {images / folder}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(required=True)
    for command in (download, prepare):
        sub = commands.add_parser(command.__name__)
        sub.set_defaults(run=command)
        sub.add_argument("selection", type=Path)
        sub.add_argument("workdir", type=Path, help="scratch directory for originals and review sheets")
        if command is prepare:
            sub.add_argument("collection", type=Path, help="directory holding images/ and reference/")
            sub.add_argument("--chain", required=True, help="chain name recorded in the sources, such as MK2")
            sub.add_argument("--folder", help="folder under images/ (default: the chain name)")
            sub.add_argument("--replace", action="store_true", help="redo photos already filed")
    args = parser.parse_args()
    args.run(args)


if __name__ == "__main__":
    main()
