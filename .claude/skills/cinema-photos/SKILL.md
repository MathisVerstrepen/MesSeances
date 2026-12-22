---
name: cinema-photos
description: Describes which cinema photos to look for and how to prepare them for MesSeances (size, ratio, framing, weight, format). Use when searching for, choosing, cropping, exporting or uploading a cinema photo for /admin/cinemas.
---

# Cinema Photos

One photo per cinema. It fills the wide cinema page header and the small cinema cards, always cropped by `object-cover`.

## What to look for

| | Ideal | Minimum |
| --- | --- | --- |
| Width | 2720 px or more | 1800 px |
| Ratio | 16:9 to 2:1, landscape | 3:2 |
| Format | Original JPEG | PNG or static WebP |

- Show the facade with the cinema's sign, sharp and well lit. Dusk with the neon on works well.
- Check that the photo shows this cinema, at this address, with its current name and sign.
- Prefer the original file over a thumbnail or a social media copy. Look for a larger version before settling.
- Avoid portrait photos, collages, added text or watermarks, dominant film posters (they date quickly), and recognizable people in the foreground.
- Check the reuse rights. The site shows no photo credit, so a license that requires one (CC BY, CC BY-SA) is not enough on its own. Prefer the user's own photos, public domain, CC0 or explicit permission.

## Framing

- **Desktop header (about 3.6:1):** only a horizontal band is visible. On a 16:9 photo it runs from 20% to 70% of the height, on a 3:2 photo from 23% to 65%.
- A dark veil covers the lower part of that band, behind the name and buttons. Put the sign about 25-35% down from the top of the photo.
- **Phone header (about 1.5:1):** the sides are cropped instead. Keep the sign near the horizontal center.
- If the sign falls outside the band, crop the photo first, provided it stays at least 1800 px wide.

## Preparing the file

- Hard limits: 5 MiB, 8192 px per side, 16.7 megapixels. HEIC, AVIF, GIF and animated images are rejected.
- Too heavy or too large: resize to 2720 px wide and export as JPEG quality 90. Otherwise send the original untouched, since the API re-encodes it.
- Never upscale a small photo or sharpen it to compensate: look for a better source.
- The API keeps at most 2720 px on the longest edge, makes the smaller sizes itself, and does not keep the original.

## Uploading

Upload only when the user asks: the photo is public immediately and replaces the previous one for good.

Use `/admin/cinemas`, with a file or a direct HTTPS link to the image (no redirect). Then open the cinema page on a wide screen and on a phone, and check that the sign is visible and sharp.
