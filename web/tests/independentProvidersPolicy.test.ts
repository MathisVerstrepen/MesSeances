import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { safeBookingUrl } from '../app/utils/bookingUrl.ts'
import { safePosterUrl } from '../app/utils/safeImageUrl.ts'
import {
  parseShowtimeSelection,
  serializeShowtimeSelection,
} from '../app/utils/showtimeResults.ts'

const source = await readFile(
  new URL('../tools/verify-crawlability.mjs', import.meta.url),
  'utf8',
)
const start = source.indexOf('function hasSafeImagePath(')
const crawler = runInNewContext(
  `${source.slice(start, source.indexOf('async function get(', start))}; ({ reservationUrl, safePosterUrl })`,
  { URL, createHash },
)

const cases = {
  scare: {
    showing: 'scare-showing-1854-12560',
    theater: 'scare-1854',
    url: 'https://latoiledemer.fr/film.html#/media/1582?showId=12560',
    otherTheater: 'scare-1855',
  },
  webedia: {
    showing: 'webedia-showing-P5385-0123456789abcdef0123456789abcdef',
    theater: 'webedia-P5385',
    url: 'https://tickets.allocine.fr/cinepolesud/reserver/r/376105',
    otherTheater: 'webedia-W0001',
  },
  cotecine: {
    showing: 'cotecine-showing-1824-628177-1796758200',
    theater: 'cotecine-1824',
    url: 'https://www.cinema-confluences.com/varennes/reserver/F628177/D1796758200/VF/188300/',
    otherTheater: 'cotecine-4464',
  },
  cinedigital: {
    showing: 'cinedigital-showing-parisleciney-90',
    theater: 'cinedigital-parisleciney',
    url: 'https://parisleciney.cine.boutique/media/41?showId=90',
    otherTheater: 'cinedigital-fontenaysousboiskosmos',
  },
  notrebilletterie: {
    showing: 'notrebilletterie-showing-ville-barentin-701',
    theater: 'notrebilletterie-ville-barentin',
    url: 'https://ville-barentin.notre-billetterie.fr/billets?kld=CINE&spec=568&seance=701',
    otherTheater: 'notrebilletterie-ville',
  },
  cinemasites: {
    showing: 'cinemasites-showing-lepalace-martigues-108569',
    theater: 'cinemasites-lepalace-martigues',
    url: 'https://www.cinema-lepalace.com/reservation/108569',
    otherTheater: 'cinemasites-lepalace',
  },
  arinasoft: {
    showing: 'arinasoft-showing-concordemitry-13110',
    theater: 'arinasoft-concordemitry',
    url: 'https://concordemitry.webticket.fr/film_detail.php?id_film=3365#acheter',
    otherTheater: 'arinasoft-concorde',
  },
} as const

function parity(
  provider: keyof typeof cases,
  url: string,
  expected: boolean,
  id?: string | null,
  theaterId?: string | null,
) {
  assert.deepEqual(
    safeBookingUrl(url, provider, id, theaterId),
    expected ? { provider, url, kind: 'booking' } : null,
    url,
  )
  assert.equal(
    crawler.reservationUrl({
      booking_url: url,
      provider,
      id,
      theater_id: theaterId,
    }),
    expected ? url : null,
    url,
  )
}

test('SCARE, Webedia, Cotecine and Ciné Digital accept canonical public HTTPS links bound to the cinema', () => {
  for (const provider of [
    'scare',
    'webedia',
    'cotecine',
    'cinedigital',
    'notrebilletterie',
    'cinemasites',
    'arinasoft',
  ] as const) {
    const c = cases[provider]
    parity(provider, c.url, true, c.showing, c.theater)
    parity(provider, c.url, true)
    for (const bad of [
      c.url.replace('https:', 'http:'),
      c.url.replace('https://', 'https://user@'),
      c.url.replace(/^https:\/\/[^/]+/, 'https://127.0.0.1'),
      c.url.replace(/^https:\/\/[^/]+/, (h) => `${h}:8443`),
      c.url.replace(/^https:\/\/[a-z]/, (h) => h.toUpperCase()),
      `${c.url} `,
      `${c.url}\n`,
      c.url.replace('/', '\\'),
      'javascript:alert(1)',
    ])
      parity(provider, bad, false, c.showing, c.theater)
    parity(provider, c.url, false, c.showing, c.otherTheater)
    parity(provider, c.url, false, null, c.theater)
    parity(provider, c.url, false, `${c.showing}x!`, c.theater)
  }
})

test('Independent links are never inferred from their host', () => {
  for (const c of Object.values(cases)) {
    assert.equal(safeBookingUrl(c.url), null)
    assert.equal(safeBookingUrl(c.url, 'ugc'), null)
  }
  assert.equal(
    safeBookingUrl(cases.scare.url, 'webedia', cases.scare.showing),
    null,
  )
})

test('SCARE s, Webedia b, Cotecine a and Ciné Digital i selections round-trip only complete showings', () => {
  for (const [provider, token] of [
    ['scare', 's1854-12560'],
    ['webedia', 'bP5385-0123456789abcdef0123456789abcdef'],
    ['cotecine', 'a1824-628177-1796758200'],
    ['cinedigital', 'iparisleciney-90'],
    ['notrebilletterie', 'hville-barentin-701'],
    ['cinemasites', 'llepalace-martigues-108569'],
    ['arinasoft', 'zconcordemitry-13110'],
  ] as const) {
    const key = `${provider}:${cases[provider].showing}`
    assert.equal(serializeShowtimeSelection([key]), token)
    assert.deepEqual(parseShowtimeSelection(token), [key])
    assert.deepEqual(parseShowtimeSelection(`${token}!`), [])
    assert.equal(serializeShowtimeSelection([`${key}!`]), undefined)
  }
  assert.deepEqual(parseShowtimeSelection('s0854-1'), [])
  // Le Luxor's ticketing prefixes its session numbers.
  const luxor = 'scare-showing-4297122-p1009-27016'
  assert.equal(
    serializeShowtimeSelection([`scare:${luxor}`]),
    's4297122-p1009-27016',
  )
  assert.deepEqual(parseShowtimeSelection('s4297122-p1009-27016'), [
    `scare:${luxor}`,
  ])
  const booking = 'https://achat.leluxor.fr/reserver/r/27016/'
  assert.deepEqual(safeBookingUrl(booking, 'scare', luxor, 'scare-4297122'), {
    provider: 'scare',
    url: booking,
    kind: 'booking',
  })
  assert.deepEqual(parseShowtimeSelection('bp5385-00'), [])
  // Repertory films are scoped to their cinema by slug.
  const repertory =
    'cotecine:cotecine-showing-4013-4013-lady-bird-0000-1795698000'
  assert.equal(
    serializeShowtimeSelection([repertory]),
    'a4013-4013-lady-bird-0000-1795698000',
  )
  assert.deepEqual(
    parseShowtimeSelection('a4013-4013-lady-bird-0000-1795698000'),
    [repertory],
  )
  for (const invalid of [
    'a0-628177-1',
    'iparisleciney',
    'iparisleciney-090',
    'iParis-90',
    'i1paris-90',
    'a1824-628177',
    'a1824-Lady-1',
    'a1824-628177-01',
  ])
    assert.deepEqual(parseShowtimeSelection(invalid), [])
})

test('Ciné Digital posters come from the shared library or the cinema itself', () => {
  const image = '/1a/1a2b3c4d-1111-2222-3333-444455556666.jpg'
  for (const [url, expected] of [
    [`https://cinemedia.cine.digital/medias/1${image}`, true],
    [`https://parisleciney.cineoffice.fr/img${image}`, true],
    [`http://parisleciney.cineoffice.fr/img${image}`, false],
    [`https://parisleciney.cineoffice.fr/vad${image}`, false],
    [`https://parisleciney.cineoffice.fr/img${image}?api_token=x`, false],
    [`https://evil.example/parisleciney.cineoffice.fr/img${image}`, false],
  ] as const) {
    assert.equal(safePosterUrl(url), expected ? url : null, url)
    assert.equal(crawler.safePosterUrl(url), expected ? url : null, url)
  }
})

test('Cotecine posters come from its poster folder', () => {
  const folder = 'https://static.cotecine.fr/tb/Affiches/340x453'
  for (const [url, expected] of [
    [`${folder}/3054_639701_SB_20213_1797932908.JPG`, true],
    [`${folder}/4330_639518.jpg`, true],
    [`${folder}/TIGER+5.JPG`, true],
    [`${folder}/../4330_639518.jpg`, false],
    [`${folder}/4330_639518.jpg?x=1`, false],
    ['http://static.cotecine.fr/tb/Affiches/340x453/1.jpg', false],
    ['https://static.cotecine.fr/img/tags/tag_vf_new.png', false],
    ['https://static.cotecine.fr.evil.example/tb/Affiches/1x1/1.jpg', false],
  ] as const) {
    assert.equal(safePosterUrl(url), expected ? url : null, url)
    assert.equal(crawler.safePosterUrl(url), expected ? url : null, url)
  }
})
