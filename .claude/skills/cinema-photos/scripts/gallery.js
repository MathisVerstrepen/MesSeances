// Run once with javascript_tool in the browser pane, on a Google Maps search:
//   https://www.google.com/maps/search/?api=1&query=<name+address>&hl=fr
// Lays the place's photos out in a numbered grid with their original size: take a
// screenshot. Then, in the same tab and without reloading Maps:
//   await cinemaPhotos.next([2], '<next name and address>')  // fields of photo 2, then the next grid
//   await cinemaPhotos.choose('<name>')                      // pick a place when a list came back
//   await cinemaPhotos.details([2])                          // fields of photo 2 only (last cinema)
// Run the whole file again if the page was reloaded.
await (async () => {
  const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
  const dated = /^(Photo|Vidéo)\s*\S\s*\S+\.? \d{4}/;
  const months = {
    janv: '01', févr: '02', mars: '03', avr: '04', mai: '05', juin: '06',
    juil: '07', août: '08', sept: '09', oct: '10', nov: '11', déc: '12',
  };
  let photos = {};

  const removeGrid = () => document.getElementById('cinema-grid')?.remove();

  async function grid() {
    removeGrid();
    await sleep(2500);
    const place = document.querySelector('h1.DUwDvf')?.textContent;
    const results = [...document.querySelectorAll('a.hfpxzc')].map(a => a.getAttribute('aria-label'));
    if (!place && results.length) return { pickAPlace: results };

    (document.querySelector('button[aria-label^="Photo de"]') ||
      document.querySelector('button[jsaction*=heroHeaderImage]'))?.click();
    await sleep(3500);

    const found = {};
    for (const tile of document.querySelectorAll('[data-photo-index]')) {
      const url = (tile.querySelector('[style*=googleusercontent]')?.style.backgroundImage || '').slice(5, -2);
      if (url) found[tile.dataset.photoIndex] = url.split('=')[0];
    }
    // The same first photo as before means Maps still shows the previous cinema.
    const stale = Boolean(found[0]) && found[0] === photos[0];
    photos = found;

    const overlay = document.createElement('div');
    overlay.id = 'cinema-grid';
    overlay.style.cssText = 'position:fixed;inset:0;z-index:999999;background:#222;display:grid;' +
      'grid-template-columns:repeat(3,1fr);grid-auto-rows:250px;gap:4px;overflow:auto';
    const sizes = {};
    await Promise.all(Object.entries(photos).map(([index, url]) => {
      const cell = document.createElement('div');
      cell.style.cssText = 'position:relative;min-height:0';
      const image = document.createElement('img');
      image.style.cssText = 'width:100%;height:100%;object-fit:contain';
      const label = document.createElement('b');
      label.style.cssText = 'position:absolute;left:0;top:0;background:#000;color:#ff0;font:16px sans-serif;padding:2px 6px';
      label.textContent = index;
      cell.append(image, label);
      overlay.append(cell);
      const loaded = new Promise(resolve => {
        image.onload = () => {
          sizes[index] = `${image.naturalWidth}x${image.naturalHeight}`;
          label.textContent = `${index} · ${sizes[index]}`;
          resolve();
        };
        image.onerror = resolve;
        image.src = `${url}=s0`;
      });
      return Promise.race([loaded, sleep(8000)]);
    }));
    document.body.append(overlay);
    await sleep(1500);
    return { place, stale, sizes };
  }

  // Source fields of the chosen grid numbers, for the selection file.
  async function details(picks) {
    removeGrid();
    const found = [];
    for (const pick of picks) {
      document.querySelector(`[data-photo-index="${pick}"]`).click();
      await sleep(2500);
      // The header holds the place or caption, the author, then "Photo – mars 2017".
      let box = [...document.querySelectorAll('span,div')].find(element =>
        !element.children.length && dated.test(element.textContent.trim()));
      while (box && box.innerText.trim().split('\n').length < 3) box = box.parentElement;
      const lines = box?.innerText.split('\n').map(line => line.trim()).filter(Boolean) ?? [];
      const at = lines.findIndex(line => dated.test(line));
      const [, month, year] = lines[at]?.match(/(\S+?)\.? (\d{4})$/) ?? [];
      const place = location.href.match(/!1s0x[0-9a-f]+:(0x[0-9a-f]+)/)?.[1];
      found.push({
        pick,
        credit: lines[at - 1] ?? '',
        date: months[month] ? `${year}-${months[month]}` : '',
        image_url: `${photos[pick]}=s0`,
        maps_url: place ? `https://www.google.com/maps?cid=${BigInt(place)}` : '',
      });
    }
    return found;
  }

  // Search from the page itself, so these functions survive.
  async function next(picks, query) {
    const previous = await details(picks);
    const input = document.querySelector('input#searchboxinput, input[name=q], input[role=combobox]');
    if (!input) return { previous, noSearchBox: true };
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, query);
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.focus();
    await sleep(500);
    (document.querySelector('#searchbox-searchbutton') ||
      document.querySelector('button[aria-label="Rechercher"]'))?.click();
    await sleep(3500);
    return { previous, ...await grid() };
  }

  async function choose(name) {
    [...document.querySelectorAll('a.hfpxzc')].find(a => a.getAttribute('aria-label') === name).click();
    await sleep(3000);
    return grid();
  }

  window.cinemaPhotos = { details, next, choose };
  return grid();
})();
