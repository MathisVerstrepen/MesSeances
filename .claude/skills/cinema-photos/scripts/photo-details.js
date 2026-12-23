// Run with javascript_tool after gallery.js, in the same tab. Set the grid numbers to
// keep on the last line. Returns their source fields for the selection file.
await (async picks => {
  const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
  const months = {
    janv: '01', févr: '02', mars: '03', avr: '04', mai: '05', juin: '06',
    juil: '07', août: '08', sept: '09', oct: '10', nov: '11', déc: '12',
  };
  document.getElementById('cinema-grid')?.remove();

  const found = [];
  for (const pick of picks) {
    document.querySelector(`[data-photo-index="${pick}"]`).click();
    await sleep(2500);
    // The header holds the place or caption, the author, then "Photo – mars 2017".
    let box = [...document.querySelectorAll('span,div')].find(element =>
      !element.children.length && /^(Photo|Vidéo)\s*\S\s*\S+\.? \d{4}/.test(element.textContent.trim()));
    while (box && box.innerText.trim().split('\n').length < 3) box = box.parentElement;
    const lines = box?.innerText.split('\n').map(line => line.trim()).filter(Boolean) ?? [];
    const dated = lines.findIndex(line => /^(Photo|Vidéo)\s*\S\s*\S+\.? \d{4}/.test(line));
    const [, month, year] = lines[dated]?.match(/(\S+?)\.? (\d{4})$/) ?? [];
    const place = location.href.match(/!1s0x[0-9a-f]+:(0x[0-9a-f]+)/)?.[1];
    found.push({
      pick,
      credit: lines[dated - 1] ?? '',
      date: months[month] ? `${year}-${months[month]}` : '',
      image_url: `${window.__cinemaPhotos[pick]}=s0`,
      maps_url: place ? `https://www.google.com/maps?cid=${BigInt(place)}` : '',
    });
  }
  return found;
})([0]);
