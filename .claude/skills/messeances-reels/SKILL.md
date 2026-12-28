---
name: messeances-reels
description: Make a MesSeances Reel (vertical video) with a synthetic French voice, from the script to the Postiz draft - ElevenLabs voice and prompt rules, editing scripts, sound mix, licence and credit, AI label, upload and cover. Use when creating, changing, narrating or publishing a Reel or any video with a voice for MesSeances.
---

# MesSeances Reels

Written on 2026-12-28 from the first Reel (Avengers in VO at Pathé cinemas). Load the skill `social-media` too: its accounts and publishing rules apply here. This repository is public: never add film posters, voice files, keys or audience figures to this folder.

## Decisions by the user

- **Voice: Victoire**, on ElevenLabs. It was preferred to Hugo, Marion and Guillaume.
- **ElevenLabs Starter plan** since 2026-12-28. Do not change the plan or buy credits.
- **AI label on** for every video with a synthetic voice. Layouts made only of real posters and times still go without it.
- Use Reels for surprising analyses, and carousels for the weekly releases.
- Publish only after the user approves the exact video **and** the exact caption.

## Script

- 20 to 24 seconds, five short sentences: hook, reveal, comparison, overall figure, question to viewers.
- The video must make sense without sound: every spoken figure is also on screen.
- Start with an ordinary spoken sentence ("Cette semaine, il y a 68 séances d'Avengers…"). A dry headline or a question at the start makes the voice overact.
- Give the period on screen and publish before it ends.

## Voice (ElevenLabs MCP)

`creative_generate_speech` with model `eleven_v4` and voice `O31r762Gb3WFygrEOGh0`. It is found as "Victoire" and shown afterwards as "Victoria - Content Creator".

- **No acting tags.** `[curious]`, `[surprised]` and exclamation marks sounded unnatural to the user. `[calm, matter of fact]` is fine. `[casual, quiet, talking to a friend]` gave the widest pitch range of all: avoid it.
- Write figures as digits, and `V.O.` with dots.
- Set `generations_count` to 1. A full take costs about 140 credits, one sentence about 65. Check what is left with `account_get_usage`.
- To fix one sentence, generate only that part and join it to the good take, with the same loudness.
- The status result gives the start and end of each word: use them for `take.json`. They can be off by 0.1 s, so check each cut.
- Claude cannot hear. Transcription checks the words, `scripts/pitch.py` gives the pitch range; only the user can judge how natural it sounds.
- Transcription hears "Dites-le" as "Dites-lui" and "Pathé" as "pâté". The second is a homophone, not a defect.

A free local voice also works without any service: Kokoro `ff_siwis`, which runs on the server. It was tried first and not kept.

## Licence

- Paid plans include a commercial licence, also for later use of what was generated during the subscription ([rule](https://elevenlabs.io/docs/help-center/legal/can-i-publish-the-content-i-generate-on-the-platform)). No credit line is needed in the caption.
- **Check that `account_get_usage` returns a paid `tier` before generating a voice to publish.** Audio made on the free plan never becomes commercial, even after subscribing: generate it again. If the plan goes back to free, the published title or caption must contain "elevenlabs.io", and commercial use is forbidden.
- Takes made before the subscription (Reel versions 3 to 6) must not be published.

## Editing

`example/` holds the first Reel, without its poster and voice. Copy it to a working folder outside the repository, add `poster.jpg` and the voice file named in `take.json`, then change `build.py` (scenes), `screenings.json` (real times, 1 for VO) and `take.json` (cuts). On mathis-S5, `~/.cache/messeances-reels/avengers-vo/` is a complete copy that renders as is. Then:

```sh
bash .claude/skills/messeances-reels/scripts/render.sh <folder> <output.mp4>
```

It cuts the voice, times the scenes on the words, draws the images (1080 x 1920, 30 per second), mixes the sound and encodes, in about 25 seconds. It never overwrites an existing video.

- `timing.py` warns when a cut falls inside a sound. "V.O. Zéro" had no silence between the words: list such a cut in `exact`, at the exact time.
- **Never saturate the voice** (`tanh` or similar): it added 4 to 8 % distortion and a metallic sound. Use plain gain, lower the music under the voice, and mute high ticks and hi-hats while it speaks.
- If the user hears a metallic voice, have them listen to the raw voice file first, to tell the mix from the voice itself.
- Keep text away from the bottom fifth and the right edge, where Instagram puts its buttons.

Checks before showing a video: contact sheet of each scene, `scripts/transcribe.py sound.wav`, duration, and a peak below 0 dB.

Python environment, if missing:

```sh
python3 -m venv ~/.cache/messeances-reels/venv
~/.cache/messeances-reels/venv/bin/pip install imageio-ffmpeg numpy soundfile pillow faster-whisper
```

`render.sh` also needs Chrome, and `playwright-core` and the site font from `web/node_modules` (`make install`). In a worktree without them, it uses `~/Documents/Dev/movieflow/web/node_modules`.

## Draft in Postiz

1. Look at what is already scheduled at that time on Instagram.
2. Create the draft with `integrationSchedulePostTool`: type `draft`, no attachment (the relay refuses files hosted on this instance), settings `post_type: post` and `made_with_ai: true`.
3. In the Orca browser, open https://postiz.diikstra.fr/launches, click the draft, then `orca upload --selector .uppy-Dashboard-input --files <video>`. Compare the checksum of the served file with the original.
4. Gear > "MesSeances Settings": check "Made with AI". Click the thumbnail > "Select Frame" to choose the cover, "Save Changes", then "Done".
5. In a narrow window, "Post ▾" opens a menu: Schedule, **Post now (publishes at once)**, Save as draft. Click only the visible entry you want.
6. Read it back with `postsListTool` and `includeAttachments`: state, date (UTC), text, video, `thumbnailTimestamp`, `made_with_ai`.
7. After the publishing time, check the state is `PUBLISHED`, then open the Reel and check the AI label shows.
