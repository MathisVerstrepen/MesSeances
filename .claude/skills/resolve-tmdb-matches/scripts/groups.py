#!/usr/bin/env python3
"""Find films without TMDB identity that belong to one local movie group.

    groups.py CACHE_DIR [--status all|unresolved|rejected] [--title REGEX]
              [--strong] [--offline]

Compares the titles of the ungrouped films of the review queue (unresolved and
rejected) with each other and with the existing local groups, then reads the
public page of each film found, for its overview, runtime and dates.

Prints the films to add to an existing group, then the new groups to create,
each with its evidence and the admin-api command, then the doubtful pairs. Films already on the same
page, through the automatic event grouping, are left out. Talks, shows, film
lectures and surprise films come from the `non_film` list. An API without that
list only gives their page, not their source ID: the next section then shows the
film lectures and surprise films. Read-only: it never runs the commands.

--strong keeps the proposals no doubt remains on. --title filters the queue.
Page lookups are kept in CACHE_DIR/pages.json; the public API allows one per
second, so a first run takes a few minutes. --offline does no new lookup.
"""

import argparse
import difflib
import functools
import json
import math
import re
import subprocess
import sys
import time
import unicodedata
import urllib.error
import urllib.request
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
from datetime import date
from pathlib import Path
from urllib.parse import quote

ROOT = Path(__file__).resolve().parents[4]
SITE, PAGE, PACE = "https://messeances.fr", 100, 1.3

# Two different labels never show the same thing: Connaissance du Monde and
# Altaïr both have a film on Bolivia, two opera houses both have a Tosca.
LABELS = [(name, re.compile(rf"\b(?:{words})\b")) for name, words in [
    ("connaissance du monde", "connaissance du monde|c du monde|cdm"),
    ("altair", "altair(?: conferences?)?"),
    ("cercle des voyageurs", "(?:le )?cercle des voyageurs"),
    ("afcae", "afcae"),
    ("comedie francaise", "(?:la )?comedie francaise(?: au cinema)?"),
    ("opera de paris", "opera (?:national )?de paris(?: fra cinema)?|opera bastille|palais garnier"),
    ("royal ballet and opera", "royal ballet (?:and|et) opera|(?:the )?royal (?:opera house|opera|ballet)|rbo|roh"),
    ("metropolitan opera", "(?:the )?metropolitan opera|met opera|met pathe live|met"),
    ("unipop", "unipop"),
    ("utl", "utl"),
]]
# Broadcast series and age labels, which name neither the film nor its producer.
NOISE = re.compile(r"\b(?:ugc viva l opera(?: fra cinema)?|viva l opera|fra cinema|pathe live|inactive|ma mini seance|"
                   r"boum des tout petits|rsm|l enfance de l art|saison|avant premiere|avp|version|vost\w*|vf)\b")
SEASON = re.compile(r"\b(?:20[23]\d(?: 20[23]\d)?|2\d 2\d)\b")
PERIOD = re.compile(r"\b(20[23]\d) (0[1-9]|1[0-2])\b")
MONTHS = "janvier fevrier mars avril mai juin juillet aout septembre octobre novembre decembre".split()
NAMED_PERIOD = re.compile(rf"\b({'|'.join(MONTHS)}) (20[23]\d)\b")
STOP = set("a au aux and avec c ce ces d dans de des du en est et il ils in l la le les of on ou par pour qu que qui s sa "
           "ses son sur the un une y".split())
# Words that say what kind of session it is: alone, they identify nothing.
WEAK = set("animation atelier cine cinema club comedy concert conference conferences cours court courts coeur coup debat "
           "festival film films janvier fevrier mars avril mai juin juillet aout septembre octobre novembre decembre "
           "hypnose impro jazz libre location masterclass metrage metrages opera programme salle scolaire seance soiree special spectacle "
           "surprise theatre trilogie visite".split())
RUNTIME_SLACK = 15
# Titles of the sessions the queue leaves out.
LECTURES = ["connaissance du monde", "cdm", "altaïr", "altair", "surprise"]


def admin(*args):
    """Run scripts/admin-api, which alone handles the token."""
    result = subprocess.run([ROOT / "scripts/admin-api", *map(str, args)], capture_output=True, text=True)
    if result.returncode:
        raise RuntimeError(f"admin-api {args[0]} failed: {result.stderr.splitlines()[0] if result.stderr else 'no output'}")
    return json.loads(result.stdout)


def list_all(*command):
    """Read every page of a list. The offset is the last argument of the command."""
    items, offset = [], 0
    while True:
        page = admin(*(part.replace("OFFSET", str(offset)) for part in command))["items"]
        items += page
        if len(page) < PAGE:
            return items
        offset += PAGE


def normalize(text):
    text = unicodedata.normalize("NFKD", (text or "").replace("œ", "oe").replace("Œ", "OE"))
    text = "".join(c for c in text if not unicodedata.combining(c)).lower()
    return " ".join(re.sub(r"[^a-z0-9]+", " ", text).split())


class Title:
    """The label, the numbers and the distinctive words of a title."""

    def __init__(self, raw):
        text = NAMED_PERIOD.sub(lambda m: f"{m[2]} {MONTHS.index(m[1]) + 1:02d}", normalize(raw))
        period = PERIOD.search(text)
        self.period = period.groups() if period else None
        if period:
            text = text.replace(period.group(), " ", 1)
        self.named = self.label = next((name for name, pattern in LABELS if pattern.search(text)), None)
        for _, pattern in LABELS:
            text = pattern.sub(" ", text)
        words = SEASON.sub(" ", NOISE.sub(" ", " ".join(text.split()))).split()
        self.numbers = {word.lstrip("0") for word in words if word.isdigit()}
        self.words = [word for word in dict.fromkeys(words) if word not in STOP and not word.isdigit() and len(word) > 1]


@functools.lru_cache(maxsize=None)
def alike(a, b):
    if min(len(a), len(b)) < 5 or abs(len(a) - len(b)) > 3:
        return False
    return difflib.SequenceMatcher(None, a, b).ratio() >= 0.87


def same_word(mine, i, theirs, j):
    """Equal, misspelt, or cut: the end of long titles is missing at several providers."""
    a, b = mine[i], theirs[j]
    if a == b:
        return True
    if 0 < i == len(mine) - 1 and len(a) >= 3 and b.startswith(a) or 0 < j == len(theirs) - 1 and len(b) >= 3 and a.startswith(b):
        return True
    return alike(a, b)


def compare(a, b, weight):
    """Return (coverage of the shorter title, number of shared distinctive words), or None."""
    if a.label and b.label and a.label != b.label or (a.label == "afcae") != (b.label == "afcae"):
        return None
    if a.numbers != b.numbers and (a.numbers and b.numbers or a.label == "afcae"):
        return None
    if a.label == b.label == "afcae":
        return (1.0, 2) if a.numbers else None
    if not a.words or not b.words:
        return None
    shared, used = [], set()
    for i, word in enumerate(a.words):
        for j in range(len(b.words)):
            if j not in used and same_word(a.words, i, b.words, j):
                shared.append(word)
                used.add(j)
                break
    strong = [word for word in shared if word not in WEAK]
    if not strong:
        return None
    # A one-word title must open the other, or be half of it: PARIS is not NOTRE-DAME DE PARIS.
    if len(strong) == 1 and len(a.words) != len(b.words):
        longer = max(a.words, b.words, key=len)
        if len(longer) > 2 and not (same_word(a.words, 0, b.words, 0)):
            return None
    total = min(sum(map(weight, a.words)), sum(map(weight, b.words)))
    return min(1.0, sum(map(weight, shared)) / total), len(strong)


class Pages:
    """Public page of a source or a group, looked up by its slug."""

    def __init__(self, path, offline):
        self.path, self.offline, self.last = path, offline, 0.0
        self.known = json.loads(path.read_text()) if path.exists() else {}
        self.today = date.today().isoformat()

    def get(self, slug):
        entry = self.known.get(slug)
        if self.offline or entry and entry["read"] == self.today:
            return entry or {}
        for _ in range(4):
            time.sleep(max(0.0, self.last + PACE - time.monotonic()))
            self.last = time.monotonic()
            request = urllib.request.Request(f"{SITE}/api/v1/movies/{quote(slug, safe='')}/showtimes?date={self.today}",
                                             headers={"User-Agent": "Mozilla/5.0"})
            try:
                with urllib.request.urlopen(request, timeout=20) as response:
                    data = json.load(response)
                movie = data["movie"]
                entry = {"page": movie["slug"], "title": movie["title"], "runtime": movie.get("runtime_minutes") or 0,
                         "overview": movie.get("overview") or "", "dates": data.get("available_dates") or []}
                break
            except urllib.error.HTTPError as error:
                if error.code == 404:
                    entry = {}
                    break
                time.sleep(5)
            except (OSError, ValueError, KeyError):
                time.sleep(2)
        else:
            return {}
        entry["read"] = self.today
        self.known[slug] = entry
        return entry

    def save(self):
        self.path.write_text(json.dumps(self.known, ensure_ascii=False))


class Film:
    """An ungrouped film of the queue."""

    def __init__(self, item):
        self.provider, self.id = item["source_provider"], item["source_movie_id"]
        self.raw, self.runtime = item["source_title"], item["source_runtime_minutes"] or 0
        self.status, self.poster = item["status"], item.get("source_poster_url")
        self.candidates = item.get("candidates") or []
        self.titles = [Title(self.raw)]
        self.slug = f"{self.provider}-film-{self.id}"
        self.page = {}

    @property
    def runtimes(self):
        return [self.runtime] if self.runtime else []

    def key(self):
        return {"source_provider": self.provider, "source_movie_id": self.id}


class Group:
    """An existing local group. Its label is the one most of its titles carry."""

    def __init__(self, item):
        self.slug = self.id = item["local_movie_id"]
        present = [m for m in item["members"] if m["available"] and m["source_title"]]
        self.available, self.size = len(present), len(item["members"])
        self.raws = list(dict.fromkeys(m["source_title"] for m in present))
        self.titles = [Title(raw) for raw in self.raws]
        labels = Counter(title.label for title in self.titles if title.label)
        self.label = labels.most_common(1)[0][0] if labels else None
        numbers = Counter(tuple(title.numbers) for title in self.titles if title.label == "afcae")
        usual = set(numbers.most_common(1)[0][0]) if numbers else None
        # One stray member must not pull its own film into the group.
        self.strays = [raw for raw, title in zip(self.raws, self.titles)
                       if title.label and title.label != self.label or usual is not None and title.numbers != usual]
        self.titles = [title for raw, title in zip(self.raws, self.titles) if raw not in self.strays]
        self.strays = [raw for raw in self.strays if usual is None or Title(raw).numbers]
        for title in self.titles:
            title.label = title.label or self.label
        self.runtimes = sorted({m["source_runtime_minutes"] for m in present if m["source_runtime_minutes"]})
        self.page = {}


class Lecture:
    """A page of the classes the queue leaves out. Its source is unknown."""

    def __init__(self, item):
        values = item["values"]
        self.raw = values["title"]
        self.titles = [Title(self.raw)]
        self.runtimes = [values["runtime_minutes"]] if values["runtime_minutes"] else []
        self.page = {"page": f"film-{item['id']}", "overview": values.get("overview") or ""}
        self.showtimes = item["showtime_count"]


def non_films():
    """The sessions the unresolved list leaves out, None on an API without them."""
    try:
        return list_all("matches", "non_film", str(PAGE), "OFFSET")
    except RuntimeError as error:
        if "HTTP 400" not in str(error):
            raise
        return None


def lectures():
    found = {}
    for words in LECTURES:
        for item in admin("movie-search", words, PAGE)["items"]:
            if item["showtime_count"] and (item["values"].get("non_film") or "").startswith("screening:"):
                found[item["id"]] = Lecture(item)
    return list(found.values())


def same_overview(a, b):
    """Share of the shorter text's word triples found in the other."""
    a, b = (normalize(text).split() for text in (a, b))
    if min(len(a), len(b)) < 15:
        return None
    triples = [set(zip(words, words[1:], words[2:])) for words in (a, b)]
    return len(triples[0] & triples[1]) / min(map(len, triples))


def judge(film, other, weight):
    """Return (strong, coverage, doubts, proofs) for a film and a film or group, or None."""
    verdicts = [verdict for mine in film.titles for theirs in other.titles
                if (verdict := judge_titles(film, mine, other, theirs, weight))]
    return max(verdicts, key=lambda verdict: (-len(verdict[2]), verdict[1]), default=None)


def judge_titles(film, mine, other, theirs, weight):
    result = compare(mine, theirs, weight)
    if not result or result[0] < 0.75:
        return None
    coverage, shared = result
    # A group that already holds this very title without its label raises no doubt.
    known = mine.words == theirs.words and mine.named == theirs.named
    doubts, proofs = [], []
    if coverage < 0.99:
        doubts.append(f"titles agree at {coverage:.0%}")
    if shared < 2 and mine.words != theirs.words and not (mine.label and mine.label == theirs.label):
        doubts.append("one word in common")
    if bool(mine.label) != bool(theirs.label) and not known:
        doubts.append(f"only one is labelled {mine.label or theirs.label}")
    if mine.numbers != theirs.numbers:
        doubts.append("a number on one side only")
    if mine.period != theirs.period and (mine.period and theirs.period or mine.label == "afcae"):
        doubts.append(f"months {' and '.join('-'.join(title.period or ('unknown',)) for title in (mine, theirs))}")
    if film.runtimes and other.runtimes:
        gap = min(abs(a - b) for a in film.runtimes for b in other.runtimes)
        if gap > RUNTIME_SLACK:
            if "one word in common" in doubts:
                return None
            doubts.append(f"runtimes {gap} min apart")
        else:
            proofs.append("same runtime" if gap <= 2 else f"runtimes {gap} min apart")
    overview = same_overview(film.page.get("overview", ""), other.page.get("overview", ""))
    if overview is not None and overview >= 0.5:
        proofs.append("same overview")
        doubts = [doubt for doubt in doubts if doubt.startswith(("months", "runtimes"))]
    elif overview is not None:
        proofs.append("overviews worded differently")
    return not doubts, coverage, doubts, proofs


def span(page):
    dates = page.get("dates") or []
    if not dates:
        return "no upcoming date" if page.get("page") else "page unknown"
    return dates[0] if len(dates) == 1 else f"{dates[0]} to {dates[-1]} ({len(dates)} days)"


def describe(film, verdict=None):
    line = f"   {film.provider} {film.id} | {film.raw} | {film.runtime or '?'} min | {span(film.page)} | {film.status}"
    if film.page.get("page"):
        line += f" | {film.page['page']}"
    if verdict:
        _, _, doubts, proofs = verdict
        line += f"\n      {'; '.join(proofs) or 'title only'}" + (f"  CHECK: {'; '.join(doubts)}" if doubts else "")
    return line


def command(path, body):
    text = json.dumps(body, ensure_ascii=False).replace("'", "'\\''")
    return f"   scripts/admin-api post {path} '{text}'"


def clusters(edges, compatible):
    """Join the films of each edge, best proof first, when every member agrees with every other."""
    home = {}
    for a, b in edges:
        left, right = home.get(a, [a]), home.get(b, [b])
        if left is not right and all(compatible(x, y) for x in left for y in right):
            joined = left + right
            home.update(dict.fromkeys(joined, joined))
    return list({id(members): members for members in home.values()}.values())


def best_primary(members):
    """The member whose title, overview and poster will show on the page."""
    return max(members, key=lambda f: (bool(f.page.get("overview")), bool(f.poster), bool(f.runtime), f.raw != f.raw.upper(), len(f.raw)))


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("cache", type=Path)
    parser.add_argument("--status", default="all", choices=["all", "unresolved", "rejected"])
    parser.add_argument("--title", type=lambda value: re.compile(value, re.IGNORECASE))
    parser.add_argument("--strong", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    args.cache.mkdir(parents=True, exist_ok=True)
    pages = Pages(args.cache / "pages.json", args.offline)

    statuses = ["unresolved", "rejected"] if args.status == "all" else [args.status]
    with ThreadPoolExecutor(4) as pool:
        special = pool.submit(non_films) if args.status != "rejected" else None
        lists = [pool.submit(list_all, "matches", status, str(PAGE), "OFFSET") for status in statuses]
        groups = [Group(item) for item in list_all("get", f"/local-movie-groups?limit={PAGE}&offset=OFFSET")]
        listed = special.result() if special else []
        special = lectures() if listed is None else []
        items = [item for rows in lists for item in rows.result()] + (listed or [])
        films = [Film(item) for item in {(i["source_provider"], i["source_movie_id"]): i for i in items}.values()]
    groups = [group for group in groups if group.available]
    counts = Counter(word for entry in films + groups for word in {w for t in entry.titles for w in t.words})
    total = len(films) + len(groups)

    def weight(word):
        return math.log(1 + total / (1 + counts[word])) * (0.3 if word in WEAK else 1)

    wanted = [film for film in films if not args.title or args.title.search(film.raw)]
    with_group = [(film, group) for film in wanted for group in groups if judge(film, group, weight)]
    chosen = set(wanted)
    pairs = [(a, b) for i, a in enumerate(films) for b in films[i + 1:]
             if (a in chosen or b in chosen) and judge(a, b, weight)]
    outside = [(page, group) for page in special for group in groups
               if (not args.title or args.title.search(page.raw)) and judge(page, group, weight)]
    looked = list(dict.fromkeys([entry for pair in with_group + pairs for entry in pair] + [group for _, group in outside]))
    print(f"{len(films)} ungrouped films, {len(groups)} groups on show, {len(looked)} pages to read", file=sys.stderr)
    try:
        for entry in looked:
            entry.page = pages.get(entry.slug)
    finally:
        pages.save()

    def apart(a, b):
        return not a.page.get("page") or a.page.get("page") != b.page.get("page")

    joined = {film for film, group in with_group if not apart(film, group)}
    proposals = defaultdict(list)
    for film, group in with_group:
        verdict = film not in joined and judge(film, group, weight)
        if verdict and (verdict[0] or not args.strong):
            proposals[group].append((film, verdict))
    taken = Counter(film for rows in proposals.values() for film, _ in rows)
    certain = Counter(film for rows in proposals.values() for film, verdict in rows if verdict[0])

    print(f"\n# Add to an existing group: {len(taken)} films, {len(proposals)} groups")
    for group, rows in sorted(proposals.items(), key=lambda row: (-any(v[0] for _, v in row[1]), row[0].raws[0].casefold())):
        print(f"\n{group.id} | {group.page.get('title') or group.raws[0]} | {'/'.join(map(str, group.runtimes)) or '?'} min | "
              f"{span(group.page)} | {group.available} of {group.size} on show | {group.page.get('page', '?')}")
        for film, verdict in sorted(rows, key=lambda row: (not row[1][0], row[0].raw.casefold())):
            print(describe(film, verdict) + (f"  ({taken[film]} groups possible)" if taken[film] > 1 else ""))
        sure = [film for film, verdict in rows if verdict[0] and (taken[film] == 1 or certain[film] == 1 and "same overview" in verdict[3])]
        if sure:
            print(command(f"/local-movie-groups/{group.id}/members", {"members": [film.key() for film in sure]}))

    free = [film for film in films if film not in joined and not taken[film]]
    keep = set(free)
    verdicts = {(a, b): judge(a, b, weight) for a, b in pairs if a in keep and b in keep and apart(a, b)}
    edges = sorted((pair for pair, verdict in verdicts.items() if verdict and verdict[0]),
                   key=lambda pair: ("same overview" not in verdicts[pair][3], "same runtime" not in verdicts[pair][3]))
    new = clusters(edges, lambda a, b: not apart(a, b) or judge(a, b, weight))
    grouped = {film: number for number, members in enumerate(new) for film in members}
    for title, known in (("New groups", False), ("New groups, unless TMDB has the film", True)):
        rows = [members for members in new if any(film.candidates for film in members) == known]
        print(f"\n# {title}: {len(rows)}")
        for members in sorted(rows, key=lambda row: row[0].raw.casefold()):
            primary = best_primary(members)
            print(f"\n{primary.page.get('title') or primary.raw}")
            for film in sorted(members, key=lambda f: (f is not primary, f.raw.casefold())):
                found = [v for pair, v in verdicts.items() if film in pair and v and pair[0] in members and pair[1] in members]
                print(describe(film, max(found, key=lambda v: (v[0], len(v[3]))) if found else None))
            candidates = {c["id"]: c["title"] for film in members for c in film.candidates}
            if candidates:
                print("   TMDB: " + ", ".join(f"{i} {name}" for i, name in list(candidates.items())[:5]))
            print(command("/local-movie-groups", {"members": [film.key() for film in members], "primary": primary.key()}))
    if not args.strong:
        doubtful = [(pair, verdict) for pair, verdict in verdicts.items()
                    if verdict and not verdict[0] and (grouped.get(pair[0], -1) != grouped.get(pair[1], -2))]
        print(f"\n# Pairs to check: {len(doubtful)}")
        for (a, b), verdict in sorted(doubtful, key=lambda row: row[0][0].raw.casefold()):
            print(f"\n{describe(a)}\n{describe(b, verdict)}")

    rows, seen = defaultdict(list), {entry.page.get("page") for entry in looked}
    for page, group in outside:
        verdict = page.page["page"] not in seen and judge(page, group, weight)
        if verdict and (verdict[0] or not args.strong):
            rows[group].append((page, verdict))
    print(f"\n# Outside the queue, page only: {len({page for found in rows.values() for page, _ in found})}")
    for group, found in sorted(rows.items(), key=lambda row: row[0].raws[0].casefold()):
        print(f"\n{group.id} | {group.page.get('title') or group.raws[0]} | {group.page.get('page', '?')}")
        for page, (_, _, doubts, proofs) in found:
            print(f"   {page.page['page']} | {page.raw} | {'/'.join(map(str, page.runtimes)) or '?'} min | {page.showtimes} screenings\n"
                  f"      {'; '.join(proofs) or 'title only'}" + (f"  CHECK: {'; '.join(doubts)}" if doubts else ""))

    strays = [group for group in groups if group.strays]
    print(f"\n# Groups with a member that looks out of place: {len(strays)}")
    for group in strays:
        print(f"   {group.id} | {group.raws[0] if group.raws[0] not in group.strays else group.raws[-1]} | {' ; '.join(group.strays)}")


if __name__ == "__main__":
    main()
