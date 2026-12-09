import { mkdir, readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import process from 'node:process'
import { chromium } from '@playwright/test'

// Static, local-only artwork: no application server, API or external fonts.
// Showtimes and posters are illustrative, so the previews never go stale.
const font = `data:font/woff2;base64,${(
  await readFile(
    new URL(
      '../node_modules/@fontsource-variable/noto-sans/files/noto-sans-latin-wght-normal.woff2',
      import.meta.url,
    ),
  )
).toString('base64')}`
const output = new URL('../public/images/social/', import.meta.url)
await mkdir(output, { recursive: true })

const ink = '#27272a'
const icon = (size, paths, stroke = ink) =>
  `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${stroke}" stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" aria-hidden="true">${paths}</svg>`
// Same clapper as public/favicon.svg, and the Lucide search icon.
const clapper = icon(
  54,
  '<path d="m12.296 3.464 3.02 3.956"/><path d="M20.2 6 3 11l-.9-2.4c-.3-1.1.3-2.2 1.3-2.5l13.5-4c1.1-.3 2.2.3 2.5 1.3z"/><path d="M3 11h18v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="m6.18 5.276 3.1 3.899"/>',
)
const search = icon(
  24,
  '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.34-4.34"/>',
  '#fff',
)

const sharedCss = `
  @font-face { font-family: Noto; src: url('${font}'); font-weight: 100 900; }
  * { box-sizing: border-box; margin: 0; }
  body { width: 1200px; height: 630px; overflow: hidden; background: #fff; color: ${ink}; font-family: Noto, sans-serif; }
  .hero { display: flex; height: 352px; align-items: flex-start; justify-content: space-between; padding: 74px 64px 0; border-bottom: 3px solid ${ink}; }
  .wordmark { font-weight: 900; line-height: .74; letter-spacing: -0.085em; text-transform: uppercase; }
  .wordmark span { color: #991b1b; }
  .side { position: relative; padding-top: 104px; }
  .badge { position: absolute; top: -10px; left: 0; display: grid; width: 88px; height: 88px; place-items: center; border: 3px solid ${ink}; border-radius: 12px; background: #ffcf3f; box-shadow: 6px 6px 0 ${ink}; transform: rotate(6deg); }
  .tagline { font-size: 39px; font-weight: 900; line-height: 1.04; letter-spacing: -0.04em; }
  .tagline mark { display: inline-block; margin: 6px 0 0 -8px; padding: 0 8px; background: #a8bfa3; color: inherit; line-height: 1.12; }
  .band { position: relative; height: 278px; overflow: hidden; background-color: #f8f7f2; background-image: linear-gradient(rgba(39,39,42,.09) 1.5px, transparent 1.5px), linear-gradient(90deg, rgba(39,39,42,.09) 1.5px, transparent 1.5px); background-size: 30px 30px; }
  .label { font-size: 15px; font-weight: 800; letter-spacing: .16em; text-transform: uppercase; }
`

// Home: timeline from 14h to 23h, past showtimes, a "now" marker, then the next one.
const home = () => {
  const from = 14
  const to = 23
  const hours = Array.from(
    { length: to - from + 1 },
    (_, index) => from + index,
  )
  const left = (hour) => `${((hour - from) / (to - from)) * 100}%`
  const width = (duration) => `${(duration / (to - from)) * 100}%`
  const showtimes = [
    { start: 14.5, duration: 2.1, row: 0, time: '14h30', meta: 'VF · 2D' },
    {
      start: 17.25,
      duration: 2,
      row: 0,
      time: '17h15',
      meta: 'VOSTFR · Dolby',
      tone: 'dark',
    },
    {
      start: 20.75,
      duration: 2.25,
      row: 1,
      time: '20h45',
      meta: 'VOST · IMAX',
      tone: 'next',
    },
  ]
  const now = 19.6
  return {
    css: `
      .wordmark { font-size: 150px; }
      .lane { position: absolute; inset: 0 64px; }
      .hour { position: absolute; top: 52px; bottom: 0; width: 1.5px; background: rgba(39,39,42,.2); }
      .tick { position: absolute; top: 22px; font-size: 15px; font-weight: 800; letter-spacing: .1em; transform: translateX(-50%); }
      .showtime { position: absolute; height: 78px; padding: 11px 16px; border: 3px solid ${ink}; border-radius: 6px; background: #ebe8e1; box-shadow: 7px 7px 0 ${ink}; }
      .showtime b { display: block; font-size: 25px; font-weight: 900; line-height: 1.15; letter-spacing: -.03em; }
      .showtime small { font-size: 16px; font-weight: 700; color: #52525b; }
      .showtime.dark { background: ${ink}; color: #fff; }
      .showtime.dark small { color: #d4d4d8; }
      .showtime.next { background: #ffcf3f; }
      .showtime.next small { color: ${ink}; }
      .now { position: absolute; top: 52px; bottom: 0; width: 3px; margin-left: -1.5px; background: #991b1b; }
      .now::before { position: absolute; top: -7px; left: -6px; width: 15px; height: 15px; border-radius: 50%; background: #991b1b; content: ''; }`,
    body: `
      <div class="hero">
        <div class="wordmark">Mes<span>.</span><br>Seances</div>
        <div class="side">
          <div class="badge">${clapper}</div>
          <p class="tagline">Le bon film.<br>Le bon cinéma.<br><mark>Au bon moment.</mark></p>
        </div>
      </div>
      <div class="band"><div class="lane">
        ${hours.map((hour) => `<span class="hour" style="left:${left(hour)}"></span>`).join('')}
        ${hours
          .filter((hour) => hour % 2 === 0)
          .map(
            (hour) =>
              `<span class="tick" style="left:${left(hour)}">${hour}h00</span>`,
          )
          .join('')}
        <span class="now" style="left:${left(now)}"></span>
        ${showtimes
          .map(
            (showtime) =>
              `<div class="showtime ${showtime.tone ?? ''}" style="left:${left(showtime.start)};top:${66 + showtime.row * 86}px;width:${width(showtime.duration)}"><b>${showtime.time}</b><small>${showtime.meta}</small></div>`,
          )
          .join('')}
      </div></div>`,
  }
}

// Films: the catalogue hero, its yellow search panel, then abstract poster tops.
const films = () => {
  // Flat geometric artwork on a 100 × 150 poster; no real film imagery.
  const posters = [
    `<rect width="100" height="150" fill="${ink}"/><circle cx="50" cy="40" r="22" fill="#ffcf3f"/><rect y="54" width="100" height="96" fill="#3f3f46"/>`,
    `<rect width="100" height="150" fill="#a8bfa3"/><path d="M-10 50 50-10h22L-10 72zM-10 98 98-10h22L-10 120z" fill="${ink}"/>`,
    `<rect width="100" height="150" fill="#991b1b"/><circle cx="62" cy="34" r="26" fill="#f8f7f2"/><circle cx="28" cy="66" r="11" fill="${ink}"/>`,
    `<rect width="100" height="150" fill="#1f6f78"/><path d="M0 84 36 24l22 34 14-18 28 44v66H0z" fill="#ffcf3f"/><circle cx="78" cy="18" r="7" fill="#f8f7f2"/>`,
    `<rect width="100" height="150" fill="#ffcf3f"/><circle cx="50" cy="44" r="27" fill="none" stroke="${ink}" stroke-width="7"/><circle cx="50" cy="44" r="10" fill="${ink}"/>`,
    `<rect width="100" height="150" fill="#ebe8e1"/><rect width="100" height="14" fill="${ink}"/><path d="M16 150V60a34 34 0 0 1 68 0v90z" fill="#991b1b"/>`,
  ]
  return {
    css: `
      .eyebrow { margin-bottom: 34px; color: #52525b; }
      .wordmark { font-size: 196px; }
      .side { padding-top: 120px; }
      .search { position: absolute; top: 30px; left: 64px; right: 64px; display: flex; align-items: center; gap: 24px; padding: 14px 16px 14px 24px; border: 3px solid ${ink}; background: #ffcf3f; box-shadow: 8px 8px 0 ${ink}; }
      .field { display: flex; flex: 1; height: 58px; border: 3px solid ${ink}; background: #fff; }
      .field span { flex: 1; align-self: center; padding-left: 18px; font-size: 22px; font-weight: 600; color: #a1a1aa; }
      .field b { display: flex; align-items: center; gap: 10px; padding: 0 24px; background: ${ink}; color: #fff; font-size: 15px; font-weight: 800; letter-spacing: .14em; text-transform: uppercase; }
      .posters { position: absolute; top: 160px; left: 64px; right: 64px; display: grid; grid-template-columns: repeat(6, 1fr); gap: 26px; }
      .posters svg { display: block; width: 100%; height: auto; border: 3px solid ${ink}; box-shadow: 7px 7px 0 ${ink}; }`,
    body: `
      <div class="hero">
        <div>
          <p class="label eyebrow">Catalogue · En salle</p>
          <div class="wordmark">Films<span>.</span></div>
        </div>
        <div class="side">
          <div class="badge">${clapper}</div>
          <p class="tagline">Tous les films<br>à l’affiche.<br><mark>Toutes leurs séances.</mark></p>
        </div>
      </div>
      <div class="band">
        <div class="search">
          <p class="label">Rechercher<br>un film</p>
          <div class="field"><span>Titre du film</span><b>${search} Rechercher</b></div>
        </div>
        <div class="posters">
          ${posters.map((art) => `<svg viewBox="0 0 100 150" aria-hidden="true">${art}</svg>`).join('')}
        </div>
      </div>`,
  }
}

const previews = [
  { name: 'home-v1.jpg', ...home() },
  { name: 'films-v1.jpg', ...films() },
]

const browser = await chromium.launch({
  executablePath: process.env.CHROME_BIN,
})

try {
  for (const preview of previews) {
    const page = await browser.newPage({
      viewport: { width: 1200, height: 630 },
      deviceScaleFactor: 1,
    })
    await page.route('**/*', (route) => route.abort())
    await page.setContent(
      `<!doctype html><html lang="fr"><head><meta charset="utf-8"><style>${sharedCss}${preview.css}</style></head><body>${preview.body}</body></html>`,
    )
    await page.evaluate(() => document.fonts.ready)
    await page.screenshot({
      path: fileURLToPath(new URL(preview.name, output)),
      type: 'jpeg',
      quality: 92,
    })
    await page.close()
    process.stdout.write(`Created ${preview.name} (1200 × 630)\n`)
  }
} finally {
  await browser.close()
}
