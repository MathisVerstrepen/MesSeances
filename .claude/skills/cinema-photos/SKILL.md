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
- If the sign falls outside the band, move the framing point on `/admin/cinemas`: the page shows both headers as they will appear. Crop the file only to remove something, and keep it at least 1800 px wide.

## Preparing the file

- API limits: 5 MiB, 8192 px per side, 16.7 megapixels. `/admin/cinemas` reduces a photo above them to 2720 px by itself (files up to 60 MiB), so send the original. HEIC, AVIF, GIF and animated images are rejected.
- Never upscale a small photo or sharpen it to compensate: look for a better source.
- The API keeps at most 2720 px on the longest edge, makes the smaller sizes itself, and does not keep the original.

## Collecting a chain's photos

The scripts in `scripts/` find photos on Google Maps and file one per cinema into a local collection outside the repository (for example `~/Pictures/cinema`): `images/<chain>/1-20/`, plus `reference/sources.csv` and `sources.json`. A photo being on Maps does not license its reuse: the collection keeps its credit and source link, and the check above still applies.

1. Take the cinemas and their numbering from `/admin/cinemas?view=all&provider=<chain>&sort=name`, in list order (the whole chain is on one page). It needs an admin session: ask the user to sign in on it in the browser pane.
2. For the first cinema, open `https://www.google.com/maps/search/?api=1&query=<name+address>&hl=fr` in the browser pane, run [`gallery.js`](scripts/gallery.js) with `javascript_tool`, and take a screenshot of the numbered grid. Signed out, Maps shows about ten photos per place.
3. For each following cinema, call `await cinemaPhotos.next([2], '<name and address>')` in the same tab: it returns the source fields of photo 2 of the current cinema, then shows the next grid. After the last one, call `await cinemaPhotos.details([2])`. Add each result to a selection file with the cinema's number, slug (such as `mk2-gambetta`), name and address. The format is at the top of [`photos.py`](scripts/photos.py).
4. Download, then read `WORKDIR/review.jpg`: its ruler gives the `top` of each 16:9 crop.

   ```sh
   python3 .claude/skills/cinema-photos/scripts/photos.py download selection.json WORKDIR
   ```

5. File the photos, then read `WORKDIR/contact-sheet.jpg`: each sign should sit between the green lines. To fix a crop, change `top` and add `--replace`.

   ```sh
   python3 .claude/skills/cinema-photos/scripts/photos.py prepare selection.json WORKDIR COLLECTION --chain MK2
   ```

6. Update the count and folder list in the collection's `README.txt`, and note the compromises (interior view, old facade, too small a logo) in `reference/<chain>-notes.txt`.

`WORKDIR` is a scratch directory. `photos.py` needs Python 3 and Pillow.

What goes wrong:

- A place's gallery often holds photos of a neighbouring cinema or of the opposite bank (MK2 Bastille, Odéon, Quai de Seine and Quai de Loire). Identify the cinema from its sign and facade.
- A search may return a list: the result then gives the names. Call `await cinemaPhotos.choose('<name>')`.
- `stale: true` means Maps still shows the previous cinema, and two searches can end on the same place (a cinema inside a casino). Check the place name, or open the search URL and run `gallery.js` again.
- Photos from before a renovation stay listed (MK2 Nation).

## Uploading

Upload only when the user asks: the photo is public immediately and replaces the previous one for good.

On `/admin/cinemas`, « Sans photo » lists the cinemas by number of upcoming showtimes, and `?cinema=<public cinema ID>` opens one directly.

- **One photo:** choose or drop a file, or paste (Ctrl+V) an image or a direct HTTPS link (no redirect). Adjust the framing point, then `Ctrl+Enter` saves and opens the next cinema.
- **A collection:** « Ajouter des photos » or drop several files. Each goes to the cinema its name matches (`12-mk2-gambetta.jpg`: the leading number is ignored; the name, name and city, or public cinema ID must point to a single cinema). Associate the files marked « À associer », check the others, then send everything with `Ctrl+S`. Failed files stay in the list with their reason.
- « Trop petite » marks a photo under 1800 px wide: look for a larger one.

Then open the cinema page on a wide screen and on a phone, and check that the sign is visible and sharp.
