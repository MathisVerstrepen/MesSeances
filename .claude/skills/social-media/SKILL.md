---
name: social-media
description: Facts and rules for the official MesSeances social media accounts (X, Facebook, Instagram, Threads), Postiz and Buffer - URLs, bios, links, visuals, image sizes, post formats, publishing limits. Use when writing, preparing, scheduling or publishing a post, editing a profile, banner, bio or link, adding or removing an account, or connecting a network to Postiz or Buffer.
---

# MesSeances Social Media

Set up on 2026-12-23. When you change an account, update this file in the same pull request. This repository is public: never write passwords, API keys, phone numbers, personal account names or audience figures here.

## Rules

- **Publish nothing without the user's approval of the exact text and image.** This covers posts, stories, replies, follows, reposts and direct messages.
- Never open paid features: "Promouvoir", "Booster", ads, subscriptions.
- Never type or ask for a password. If a session is missing, let the user sign in.
- Do not change the X display name or photo: the blue check disappears until X has reviewed the change.
- **X in the browser is allowed at a human pace** (user's decision, 2026-12-28): post, delete, browse, search, read replies or statistics. It is a question of dose: one tab, one action after another, with the pauses a person would make. Never several agents or tabs at once, bulk searches, or mass likes, follows or replies. On 2026-12-23, 27 searches in about one minute over three tabs triggered X's bot check, which only the user can clear. If it appears, stop and tell the user.
- Check which account is signed in before acting. The browser may offer the user's personal account, especially on Threads.

## Accounts

`web/app/utils/socialProfiles.ts` holds the URLs. It feeds the footer icons and the `sameAs` list of the site's `Organization` structured data.

| Network | Address | Type | Link to the site |
| --- | --- | --- | --- |
| X | https://x.com/MesSeances | Account with blue check | Website field, and at the end of the bio |
| Facebook | https://www.facebook.com/MesSeances | Page, "Site Web de divertissement" | Website field, and the "En savoir plus" button |
| Instagram | https://www.instagram.com/messeances/ | Professional account, same category (hidden) | Profile link |
| Threads | https://www.threads.com/@messeances | Public profile, created from the Instagram account | Profile link |

Display name everywhere: `MesSeances`. Public contact: `contact@messeances.fr`. No phone number: a Facebook Page can only show it to everyone or not have it.

### Bios

- **X:** Trouvez la séance de ciné qui colle à votre emploi du temps. Horaires, VF ou VOSTFR, IMAX, Dolby… dans plus de 1 400 cinémas. messeances.fr
- **Facebook:** Trouvez la séance de ciné qui colle à votre emploi du temps, dans plus de 1400 cinémas.
- **Instagram and Threads:** Le bon film. Le bon cinéma. Au bon moment. *(new line)* 🎬 Les séances de plus de 1400 cinémas

If the number of cinemas changes, update every bio.

### Editing limits

- **X:** the address stays in the bio because the Website field did not show in the mobile app from another account.
- **Instagram:** 150 characters at most, but the web version hides the end of a long bio behind "more". Stay near 95. Links can only be edited in the mobile app; bio and photo also on the web.
- **Threads:** bio, links and photo can be edited on the web. Confirm the last "Done", then reload to check.
- **Facebook:** changing the profile photo or cover creates a public post.

## Visual identity

Slogan: **Le bon film. Le bon cinéma. Au bon moment.** Same style as the site (see `DESIGN.md`): Noto Sans 900, ink `#27272a`, paper `#f8f7f2` with a light grid, yellow `#ffcf3f`, green `#a8bfa3`, hard offset shadows.

Sources are in `assets/`. They read the font from `web/node_modules` (run `make install` first).

| File | Size | Used for |
| --- | --- | --- |
| `assets/avatar.html` | 1024 x 1024 | Facebook, Instagram and Threads photo |
| `assets/x-banner.html` | 1500 x 500 | X banner |
| `assets/facebook-cover.html` | 1702 x 630 | Facebook cover |

```sh
google-chrome --headless=new --hide-scrollbars --allow-file-access-from-files \
  --window-size=1500,500 --screenshot=/tmp/x-banner.png \
  "file://$PWD/.claude/skills/social-media/assets/x-banner.html"
```

Safe area of the X banner: the web shows only the central 1250 px, and the avatar covers the bottom left up to x=480. On Android, the status bar covers the top 111 px, and buttons cover x 60-205 and 940-1440 between y 218 and 364. Instagram and Threads have no banner.

## Posts

X comes first: it is the only network that has already brought visits. Reuse the same content elsewhere instead of writing something specific.

| Network | Image | Link in the post |
| --- | --- | --- |
| X, one image | 1600 x 900 (16:9) | Clickable |
| X, two to four images | 1400 x 1200 (7:6) | Clickable |
| Threads | 1080 x 1350 (4:5) | Clickable |
| Facebook | 1080 x 1350 (4:5) | Clickable |
| Instagram | 1080 x 1350 (4:5) | Not clickable in captions: say "lien dans la bio" |

X shows a post with several images as a swipeable carousel and crops the wide ones at the centre, to a width of about 1.18 times the height. Measured on a phone on 2026-12-28: a 16:9 image lost 34 % of its width, title and logo included. A 7:6 image stays under that limit and still gets nearly the widest tile. Square and vertical images are not cropped either, but they are shown narrower, so their text is smaller. X does not publish these rules: check the first post on a phone after a change.

On the other networks, the vertical image fills more of a phone screen. In a 4:5 image, keep text at least 40 px from the sides: the Instagram profile grid crops to 3:4. Do not enable the AI label on layouts made of real posters and real screening times (user's decision, 2026-12-23). A video with a synthetic voice does need the label: use the skill `messeances-reels` for Reels.

Film posters are allowed in visuals (user's decision, 2026-12-22). Four formats, all built from real MesSeances data:

1. **Duel:** two films compared, for example by number of screenings.
2. **Ranking:** cities or cinemas, for example the share of VOSTFR screenings.
3. **Last chance:** films about to leave cinemas.
4. **Rare gem:** a cycle, a retrospective or an unusual screening.

Before publishing figures:

- Give the period and the place in the image, and keep the query used.
- Ignore outdated screenings: the history keeps cancelled and reissued ones.
- Look films up by ID, not by title. A title search missed one film of a cycle.
- Reopen each linked page and check that the screening is still listed.
- The production `showtimes` table can hold two generations of the same programme. Keep only the latest `generation_id`, or every count doubles. Compare the total with `/statistiques`.
- The public API returns times in UTC: convert them to Paris time.
- If the text says "ce soir" or "demain", the post must go out that day. Rewrite it if the date moves.

Write in French, address readers with "vous", one idea per post. Link to the most precise page (film, cinema or city), not the home page, and add `?utm_source=<x|facebook|instagram|threads>&utm_medium=social&utm_campaign=<duel|classement|derniere-chance|pepite|noel|new-name>`. For a city on one day, use `/ville/<city>?date=<YYYY-MM-DD>` (add `&selection=classics` for older films). Do not link a prefilled `/recherche` on all cinemas: it only shows the first few in alphabetical order. Instagram and Threads already add `utm_source=ig` and `utm_source=threads` to their profile link.

Judge results in Umami on booking clicks and return visits, not on likes. The `arrivee` event gives the network (`source`) and the campaign (`campagne`) of each visit. A new campaign needs no code change: use lowercase letters without accents, digits and single hyphens (40 characters at most, no run of five digits) and keep `utm_medium=social`, or it is counted as `autre`. A new network must first be added to `web/app/utils/publicAnalytics.ts`.

## Postiz

Self-hosted scheduler at https://postiz.diikstra.fr, on the production VPS in `~/config/postiz` (read its `README.md` first). Registration is closed. The user signs in themself.

- **Connected:** the Facebook Page, Instagram and Threads, since 2026-12-23. X goes through Buffer (see below). Keys go in the `.env` file on the server and are entered by the user. Never print that file.
- **Facebook and Instagram:** share the Meta app "MesSeances Publication" (Business type, Live mode, standard access). The Instagram account must stay professional and linked to the Facebook Page. Postiz records an access end date of 2027-02-20 for both and does not renew it by itself: reconnect them before then.
- **Threads:** uses a second Meta app, "MesSeances Posts" (Threads use case, published 2026-12-23), with its own keys (`THREADS_APP_ID`, `THREADS_APP_SECRET`), not the general app ID and secret. `@messeances` is a Threads tester of that app. Postiz renews this access by itself.
- Create, schedule, move, list and delete posts with **`scripts/social`** (see below). It calls the public API of this instance with the key in `~/.config/postiz/api-key` (mode 0600, entered by the user): never read or print that file.
- **MCP:** the claude.ai "Postiz" connector goes through Postiz Cloud, whose relay refuses files hosted on this instance ("URL must contain the domain: uploads.postiz.com"). Keep it for what the script does not do, such as statistics.
- Deleting a published post in Postiz leaves it online on the network. The script refuses to do it.
- There is no automatic backup.

## Buffer (X only)

Chosen by the user on 2026-12-28 because it publishes to X through the official API on a free plan. `scripts/social` uses it for the channel `x`.

- **Free plan:** 3 channels, 10 scheduled posts per channel, one scheduled thread at a time. Never upgrade it.
- **Key:** `~/.config/buffer/api-key` (mode 0600, entered by the user), with write access to posts and assets. Never read or print it.
- **Images on X:** four at most per post, 5 MB each.
- An uploaded file cannot be deleted from Buffer.
- A published post cannot be deleted or corrected by the script. Delete it on X in the browser, once the user has agreed, then create it again.
- **Fallback:** the X API through Postiz costs $0.015 per post and $0.20 per post with a link (checked 2026-12-28), so $0.28 for a six-post thread with one link. Posting or scheduling on x.com in the browser is free. There, setting a time empties a thread: schedule single posts only.

## Scheduling a post

Write one JSON plan per publication, outside the repository. Media paths are relative to the plan, and the date is Paris time:

```json
{"date": "2026-12-29T10:00",
 "posts": [
   {"channel": "x", "text": "First post", "media": ["wide.jpg"], "thread": [{"text": "Second post", "media": []}]},
   {"channel": "facebook", "text": "Line 1\n\nLine 2", "media": ["1.jpg", "2.jpg"]},
   {"channel": "instagram", "text": "...", "media": ["reel.mp4"], "ai": true, "cover": 3.0}
 ]}
```

`thread` holds the posts after the first one, on X only. `ai` sets the AI label. `cover` is the second of the video used as Reel cover.

```sh
scripts/social create plan.json --check     # checks the plan, sends nothing
scripts/social create plan.json             # creates drafts
scripts/social schedule <id> [<id>...]      # schedules drafts: only after approval
scripts/social create plan.json --schedule  # creates and schedules: only after approval
scripts/social move <id> 2026-12-30T18:00   # keeps the state (draft or scheduled)
scripts/social list                         # yesterday to +14 days: state, link, error
scripts/social delete <id>                  # drafts and scheduled posts only
```

- A draft never goes out by itself, even when its date passes.
- `create` uploads the originals, compares each served file with its source, then reads the posts back and compares state, date, text, media, AI label and cover with the plan. Any difference ends with an error: fix it before the publishing time.
- It refuses a channel that already has a post within 30 minutes. To change the text or media of a post, delete it and create it again.
- If `create` fails after the uploads, run `list` before trying again: some posts may exist.
- After the publishing time, run `list`: the state must be `PUBLISHED` without an error. Then open each post on its network. If one failed, tell the user before publishing again.
- The four networks can share one plan. If one service fails, the other may already have its posts: run `list`.

If you must use the Postiz interface: **"Post now" appears just above "Schedule" on hover and publishes at once**, and its uploader shrinks images to 1000 px. Its Instagram preview cuts about 5 % off a 4:5 image, but the stored file is intact.

## Adding an account

1. The user creates it and signs in. Then add the photo, bio and link, and reload the page to check.
2. Add it to `web/app/utils/socialProfiles.ts` with its icon from Simple Icons, and to the expected `sameAs` list in `web/tools/verify-crawlability.mjs`.
3. Update this file. Only declare an account that MesSeances controls and that links back to the site.
