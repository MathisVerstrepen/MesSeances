// Run with javascript_tool in the browser pane, on a Google Maps search:
//   https://www.google.com/maps/search/?api=1&query=<name+address>&hl=fr
// Opens the place's photos and lays them out in a numbered grid with their original
// size. Take a screenshot, then run photo-details.js on the ones to keep.
await (async () => {
  const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
  document.getElementById('cinema-grid')?.remove();
  await sleep(2500);

  const place = document.querySelector('h1.DUwDvf')?.textContent;
  const results = [...document.querySelectorAll('a.hfpxzc')].map(a => a.getAttribute('aria-label'));
  // Several matches: click one (a.hfpxzc[aria-label="..."]) and run this again.
  if (!place && results.length) return { pickAPlace: results };

  (document.querySelector('button[aria-label^="Photo de"]') ||
    document.querySelector('button[jsaction*=heroHeaderImage]'))?.click();
  await sleep(3500);

  const photos = {};
  for (const tile of document.querySelectorAll('[data-photo-index]')) {
    const url = (tile.querySelector('[style*=googleusercontent]')?.style.backgroundImage || '').slice(5, -2);
    if (url) photos[tile.dataset.photoIndex] = url.split('=')[0];
  }
  window.__cinemaPhotos = photos;

  const grid = document.createElement('div');
  grid.id = 'cinema-grid';
  grid.style.cssText = 'position:fixed;inset:0;z-index:999999;background:#222;display:grid;' +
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
    grid.append(cell);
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
  document.body.append(grid);
  await sleep(1500);
  return { place, sizes };
})();
