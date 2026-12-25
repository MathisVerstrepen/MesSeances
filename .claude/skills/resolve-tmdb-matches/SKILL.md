---
name: resolve-tmdb-matches
description: Resolve MesSeances production TMDB correspondences (admin "Correspondances TMDB" page) through the token-authenticated admin API with scripts/admin-api, and act on other production admin pages using the admin OpenAPI spec. Use when the user asks to resolve, review, approve, reject or correct TMDB matches, to find films without TMDB identity that belong in one local movie group, or to act on production admin pages via the API.
---

# Resolve TMDB Matches in Production

You act on **production** (`https://messeances.fr`) through `scripts/admin-api`. Every approve, reject, correct and unmatch is immediately visible on the public site. Run this skill only when the user explicitly asks for it.

## Preconditions

1. Run `scripts/admin-api session`. Continue only on `{"authenticated":true}`.
2. On a missing or rejected token, stop and tell the user how to set it up (below). Never read, print, copy or regenerate the token yourself, and never fall back to `ADMIN_PASSWORD`, SSH or SQL.

Token setup (user-side, once):

```sh
# On the VPS: add ADMIN_API_TOKEN=$(openssl rand -hex 32) to deploy/.env.production, then recreate the api service.
# Locally: store the same value, mode 600.
install -m 600 /dev/null ~/.config/messeances/admin-token && $EDITOR ~/.config/messeances/admin-token
```

## Commands

```sh
scripts/admin-api matches [unresolved|rejected|matched|non_film] [limit<=100] [offset]
scripts/admin-api search "<titre>"          # TMDB search, fr-FR, max 20 results
scripts/admin-api tmdb <tmdb_id>            # runtime, release date, original title/language, overview, imdb_id
scripts/admin-api approve <provider> <source_id> <tmdb_id>
scripts/admin-api reject <provider> <source_id>
scripts/admin-api correct <provider> <source_id> <tmdb_id> <updated_at>
scripts/admin-api unmatch <provider> <source_id> <updated_at>
scripts/admin-api match-group <local-film-n> <tmdb_id>    # whole local group to TMDB
scripts/admin-api movie-search "<titre>" [limit]          # published pages: id, updated_at, values.non_film
scripts/admin-api movies-by-class <film|hidden|activity|talk|stage|screening>   # pages by effective session class
scripts/admin-api non-film <movie_id> <class|film|auto> <updated_at>
scripts/admin-api get <path> | post|put|patch|delete <path> [json]   # other /api/v1/admin routes
```

Every admin route, its parameters, body, errors and `x-risk` are documented in `api/internal/httpapi/admin_openapi.yaml` (served as `scripts/admin-api spec` outside the repo). Read only the section you need (e.g. `grep -n -A40 '^  /tmdb-matches:'`). Honor `x-risk`: `read` freely, `review` for items the user asked about, `operational` only on an explicit request for that exact action.

Poster sheets (read-only, see step 2):

```sh
.claude/skills/resolve-tmdb-matches/scripts/posters.py OUTDIR [--provider P] [--title REGEX] [--id SOURCE_ID] [--add SOURCE_ID=TMDB_ID] [--search]
.claude/skills/resolve-tmdb-matches/scripts/posters.py OUTDIR --sources-only [--status unresolved|non_film|rejected|matched]   # source posters alone, 12 per sheet
```

Local groups to complete or create (read-only, see "Local groups"):

```sh
.claude/skills/resolve-tmdb-matches/scripts/groups.py CACHE_DIR [--status all|unresolved|rejected] [--title REGEX] [--strong] [--offline]
```

Pipe JSON through `jq` to keep context small, e.g. `scripts/admin-api matches unresolved 100 | jq -c '.items[] | {source_provider, source_movie_id, source_title, source_runtime_minutes, status, candidates: [.candidates[] | {id, title, original_title, runtime_minutes, score}]}'`.

## Workflow

1. List `unresolved` items (statuses `review_required` and `unmatched`; `evaluated_at: null` means the matcher never reached the film, so wait for the next sync of its provider or decide by hand), paginating with `offset` until a page returns fewer than `limit` items. Films already attached to the right public page by their event (operas, ballets, filmed plays), next to a source that is matched or in a local group, are not listed: there is nothing to decide.
2. For each item, decide from evidence, not from the score alone:
   - Compare `source_title` with candidate `title`/`original_title` (accents, articles, subtitles, sequel numbers).
   - Compare `source_runtime_minutes` with TMDB runtime (`tmdb <id>`); within ~10 min is consistent, a larger gap needs another signal.
     A Cotecine runtime may be deduced from the session end time, and Ciné Digital publishes provisional runtimes for upcoming films: there, the poster weighs more than the runtime.
   - Compare the posters, before approving anything that is not an exact title and runtime match, and whenever TMDB has homonyms (see "Posters").
   - Read the source overview, when there is one, with `movie-search "<titre>"` (`values.overview`) and compare it with `tmdb <id>`. `source_detail_url` opens the cinema's page, which often names the director; the TMDB page (`detail_url`) names them too.
   - Check release year plausibility: films in French cinemas now are usually recent releases or known re-releases (classics, ciné-club, festivals).
   - If no candidate fits, `search` with title variants (without subtitle, original title, without accents), then confirm with `tmdb <id>`.
3. Act only when confident:
   - **approve**: one TMDB film clearly matches. Works with a listed candidate or with a manual TMDB ID found via `search`.
   - **reject**: the source is not a film in TMDB (events, opera/ballet broadcasts, concert, marathon/bundle sessions, short-film programs). See "Events and films absent from TMDB".
   - **non-film** instead of reject when the session is not an ordinary film: a room rental, privatisation, private event, blocked room or box-office entry is `hidden:rental`, `hidden:closure` or `hidden:technical` (never published); a game, quiz, VR, karaoke, workshop, animation, exhibition, visit or meeting is `activity:<kind>`; a talk without a film is `talk:lecture` or `talk:encounter`; a show performed on site (not broadcast) is `stage:show`, `stage:comedy` or `stage:hypnosis` (these three stay on cinema programmes with a badge). A travel film lecture (Connaissance du Monde, Altaïr) is `screening:film_lecture` and a surprise film `screening:surprise`: they stay in the catalog with a badge. A film with an extra (team visit, debate, masterclass) stays a film. Find the page with `movie-search`, then `non-film <id> <class> <updated_at>`; the source leaves this queue. `film` forces a film the classifier got wrong, `auto` restores the automatic class.
   - **leave unresolved and report** anything ambiguous: two plausible films, same-title remakes, missing runtime and no other signal, unclear event vs film.
4. Use `correct` only for `matched` items the user asked to fix, or for a `rejected` film TMDB has listed since, and `unmatch` for `matched` items the user asked to mark non-TMDB (a live show matched to an older production, an unrelated homonym). Pass the item's `updated_at` verbatim; a `409 review_conflict` means it changed or is locally merged: re-read, never retry blindly.
5. Do not batch more than ~25 mutations without a progress line to the user. Send them one after the other: each takes about 4 s, so run a batch in the background. Stop on repeated `5xx`/`502 tmdb_failed`/`503`.

## Posters

`posters.py` puts the source poster (first column, blue label) next to those of the candidates, five films per sheet, and prints the same rows as text with years and runtimes. Read each `sheet-NN.jpg`, and use a scratch directory as `OUTDIR`. `--search` adds the TMDB results for the source title: use it on homonyms, since the queue keeps only five candidates and the right one may be missing (Ruy Blas 2026 was the eighth). A whole unfiltered queue makes dozens of sheets: filter with `--provider`, `--title` or `--id`.

How to read them:

- Same artwork, even cropped, translated or with another release date: same film.
- Different artwork proves nothing, re-releases have new posters. Read the names on it: a director or an actor settles homonyms (Lino Ventura: *Le Deuxième Souffle* of 1966, not of 2007, both 150 min).
- Names, cast or a date that contradict the only candidate: do not approve, even if the title and runtime agree. *Dada* (Telugu, 24 December 2026) is not the Tamil film of 2023, and *Le Guet-apens* with Steve McQueen is `5916`, not the Japanese film the queue proposed.
- The title in its original language on the poster is a good query for `search` (*Nuit de carnaval*, « Карнавальная ночь »).
- For a stage or opera recording, the poster names the company and the season: match only that production.
- Before approving such a recording, run `movie-search`: other cinemas' screenings may already share a page made by a local movie group, without TMDB (`get /local-movie-groups`). A source can also sit on the group's page without being a member, through the automatic event grouping (LE CID at a SCARE cinema): approving it alone takes it off that page. Approving then makes a second page. Report it and let the user choose between the group and TMDB. To move the group to TMDB:
  1. Save its members (`get /local-movie-groups`), then `match-group local-film-<n> <tmdb_id>`. It matches every member at once, those that left the schedule and those rejected earlier included. Do not `unmerge` and approve one by one: each member out of the schedule would keep a page of its own, and the group's address with it when that member is the `primary`.
  2. Check that one page is left, that its upcoming screenings add up, and that the old addresses redirect.
- A poster shared by a retrospective says nothing about the film: use the title and the runtime.

About a third of the queue has no source poster, mostly SCARE one-off sessions, TicketingCiné and Notre-Billetterie. They need another signal.

## Truncated titles without runtime or poster

Notre-Billetterie cuts titles at about 25 characters, drops articles, accents and apostrophes, and usually gives neither runtime, poster nor director. The matcher cannot decide these, and `posters.py` cannot help, but many are obvious: do not skip them, review them apart and propose them to the user.

- Approve when the words left are the start, or the distinctive words, of a single TMDB title: AMANTS DU PONT NEUF, ANGRY BIRDS GRANDE, TERMINATOR 2 JUGEMENT DER, BILLIE CROISEE MONDES (*Billie, à la croisée des mondes*).
- When the cut title fits several films of a series, the screening dates decide: JUMANJI BIENVENUE DANS, shown two months after *Jumanji : Bienvenue dans notre Monde* (December 2026), is not *Bienvenue dans la jungle* (2017). The same goes for a short title (PATOUILLE) that a new release explains.
- Look for the same film under its full title at the same site or in another cinema with `movie-search`.
- A full, common title (JUPITER, ECLIPSE, RONDE, DON GIOVANNI, AVIS DE TEMPETE) is a homonym, not a cut title: without another signal, leave it and report it.

A runtime far from TMDB's does not rule out a match either when the title is unique and the artwork is the same: Cotecine announced 2 h 01 for *Astérix et la Surprise de César* (1 h 19), probably because the session includes something else.

## Events and films absent from TMDB

Once the TMDB matches are done, sort everything left into the lists below. Do not just count it: give the user each list, then act on the ones they accept. Titles are often too short to judge (P. ROCHE is a stage show, *L'enquête Petru Holmes* an escape game), so first look at all the source posters with `posters.py OUTDIR --sources-only` and read the overviews (`values.overview` in `movie-search`). Never download source posters with another script: they must go through the proxies.

1. **TMDB films missed so far.** The poster or the overview often settles them: an original title (*Филателия* for PHILATELIE), an actor, the synopsis of a new release (AVIS DE TEMPETE). `search` with what they say. A film with a show around it (*La Féerie des Eaux & Billie*) or shown in two parts (*Les Misérables partie 1*) is still that film: approve it.
2. **`non-film`**, when no film is the point of the session:
   - `activity:visit`: visits of the cinema; `activity:game`: escape game, quiz, karaoke evening;
   - `talk:lecture`: popular university courses (Unipop), "UTL :" sessions, art history lectures; `talk:encounter`: guests on stage, even with an extract;
   - `stage:comedy` or `stage:show`: a play, a comedian or a gala performed in the room. A filmed play looks the same on a poster: without a date and a venue on it, or a performance mentioned in the overview, leave it and report it;
   - `screening:surprise`: "Coup de cœur AFCAE" and other mystery films, even when the title does not say surprise;
   - `hidden:technical`: something sold beside the session (a buffet). It removes the page from the site: say so when proposing it.
3. **`reject`**, for films that TMDB cannot hold under that title: themed evenings, double sessions, trilogies, film clubs without a film title, short-film programmes made by a cinema or a festival, award ceremonies. The page stays on the site.
4. **Leave in the queue**, and list apart:
   - real films without a TMDB result (local documentaries, distributed short-film programmes for children). A rejection lasts as long as the title and the runtime do not change, so the film would not be matched once TMDB adds it. Reject them only if the user asks for it;
   - homonyms that nothing settles.

A rejected or non-film source can still join a local group, when several cinemas show the same event.

## Local groups

A film absent from TMDB (film lecture, opera season, concert, local documentary) keeps one public page per source until a local movie group joins them. Once the TMDB matches are done, run `groups.py` on what is left: it compares the titles of the unresolved and rejected films with each other and with the existing groups, reads the page of each one found, and prints in five parts:

1. the films to add to an existing group, with the command to do it;
2. the new groups to create, with a `primary` whose title, overview and poster will show on the page;
3. the pairs with a doubt, without a command;
4. only on an API without the `non_film` list: the pages of film lectures and surprise films that look like a group. Their source ID is unknown, so they cannot be grouped from here: report them. With that list, talks, shows, film lectures and surprise films take part in 1 to 3 like the others;
5. the existing groups with a member of another series, house or AFCAE number: report them, only `unmerge` removes a member.

A command only holds the films without `CHECK`. A first run reads about 300 pages at one per 1.3 seconds, because the public API limits each address: run it in the background. The pages stay in `CACHE_DIR` for the day.

Before running a command, read its lines:

- Under "unless TMDB has the film", the matcher's candidates are listed: when one of them is the film, approve the sources instead of grouping them (*Le Chat chapeauté*, *Jupiter*).
- The matcher ignores grouped sources, so a film TMDB lists later gets a second page from its other sources. When a TMDB page and a group share a title and a runtime, propose `match-group`.
- `same overview` is the best proof, `same runtime` alone is not one: film lectures all last 90 or 120 minutes.
- Connaissance du Monde and Altaïr both have a film on Bolivia, Brittany or Canada, and two opera houses may show the same work: never join two different labels. A title without a label (*Canada, Terre des grands espaces*) belongs to the series whose subtitle it repeats.
- The same work in two seasons makes two groups: compare the dates and the runtimes. When a film fits two groups of the same show, the two groups may have to be merged (`merge-groups`): ask.
- Short films, quizzes, room rentals and shows with an everyday title (CONCERT, LISA, VISITE) are not the same event in two cinemas unless the overview says so.

Creating a group or adding to one changes the public site: do it when the user asked for it, and give the list first when it holds doubtful films. The old pages redirect to the group. To undo, `unmerge` dissolves the whole group: save its members before. Recreating it can fail: a member that left the schedule, or whose stored decision dates from an older title (some providers reuse an ID every month), returns 409. Such a member joins again after the next sync of its provider. To correct one stray member, warn the user of this first.

## What the matcher already weighed

At each sync the matcher uses, beyond the title and the runtime, evidence that is neither stored nor shown in the queue:

- the directors, named for most films by every provider except the Cotecine ticketing funnels and most Notre-Billetterie sites;
- the production year (Ciné Digital, TicketingCiné platform cinemas, Cinéville, American Cosmograph);
- the TMDB ID or AlloCiné ID some providers publish (TicketingCiné, SCARE, Ciné Digital).

So an item still in the queue is usually absent from TMDB, listed there under another title or without its director, or a homonym no evidence settled. An undecided film is weighed again seven days after its last evaluation (24 hours for an unmatched film not shown yet), or at once when its title or runtime changes.

Do not suggest the admin TMDB rerun (`POST /tmdb-matches/rerun`) to empty the queue: it reads the database only, so it matches without directors, years and provider IDs, and it postpones the next full evaluation by up to seven days. It is only useful for films never evaluated that have left the schedule.

## Error codes

- `401 unauthorized`: token missing/invalid/not configured on server — stop.
- `404 not_found`: source no longer in the current schedule snapshot — skip.
- `409 review_conflict`: state changed, locally merged, or candidate not allowed — re-read the item, then decide.
- `502 review_failed` / `tmdb_failed`, `503 review_unavailable` / `tmdb_unavailable`: TMDB side issue — retry later, do not loop.

## Final report

End with a compact table: approved (source → TMDB id + title + year), marked non-film (class), rejected (reason), left unresolved (absent from TMDB, or homonym with its best candidates), errors. Include counts, and name the films of each list that still waits for a decision.

## Safety

- Never print or log the token, cookies, proxies, or raw provider error bodies. Download cinema posters through `posters.py`, which uses the proxies.
- Never call `x-risk: operational` routes (syncs, schedules, source toggles, geocoding, TMDB reruns/refreshes) unless the user explicitly asks for that specific action.
- Production SSH/SQL is not an alternative path for review decisions: it bypasses `ReviewService` validation.
