import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test, { type TestContext } from 'node:test'
import {
  computed,
  effectScope,
  nextTick,
  ref,
  watch,
  type ComputedRef,
  type Ref,
} from 'vue'
import ts from 'typescript'
import type { PublicTheaterImage } from '../app/types/api.ts'
import {
  cinemaLocation,
  formatCinemaCity,
} from '../app/utils/cinemaLocation.ts'
import {
  cinemaCardImageSizes,
  cinemaHeroImageSizes,
  cinemaImagePosition,
  publicCinemaImageSrcset,
  publicCinemaImageUrl,
  publicCinemaPreviewImageUrl,
} from '../app/utils/cinemaImage.ts'

const path = '/api/v1/theaters/ugc/25/image/1'
const photo = (url = path): PublicTheaterImage => ({
  url,
  width: 1200,
  height: 800,
})

test('public photo URLs use only the browser API base and normalized public metadata', () => {
  assert.equal(publicCinemaImageUrl(null, ''), '')
  assert.equal(publicCinemaImageUrl(photo(), ''), path)
  assert.equal(
    publicCinemaImageUrl(photo(), 'https://api.example.test/'),
    `https://api.example.test${path}`,
  )
  assert.equal(publicCinemaImageUrl(photo(), '/proxy'), `/proxy${path}`)
  for (const provider of [
    'ugc',
    'kinepolis',
    'pathe',
    'cgr',
    'megarama',
    'cineville',
    'mk2',
    'cinewest',
    'grandecran',
    'noecinemas',
    'veo',
  ]) {
    for (const id of [
      '0004',
      'ticketingcine-EMS1378',
      'ABC_25',
      'x'.repeat(128),
    ]) {
      const url = `/api/v1/theaters/${provider}/${id}/image/${Number.MAX_SAFE_INTEGER}`
      assert.equal(publicCinemaImageUrl(photo(url), ''), url)
    }
  }
  for (const dimension of [1, 2720])
    assert.equal(
      publicCinemaImageUrl(
        { url: path, width: dimension, height: dimension },
        '',
      ),
      path,
    )
})

test('public photo URLs reject unsafe paths and noncanonical revisions', () => {
  for (const url of [
    'https://external.example.test' + path,
    '//external.example.test' + path,
    '/api/v1/admin/theaters/ugc/25/image/1',
    '/api/v1/theaters/unknown/25/image/1',
    '/api/v1/theaters/UGC/25/image/1',
    '/api/v1/theaters/ugc//image/1',
    `/api/v1/theaters/ugc/${'x'.repeat(129)}/image/1`,
    '/api/v1/theaters/ugc/../image/1',
    '/api/v1/theaters/ugc/%2e%2e/image/1',
    '/api/v1/theaters/ugc/25%2F26/image/1',
    '/api/v1/theaters/ugc/25%5c26/image/1',
    '/api/v1/theaters/ugc/25%252F26/image/1',
    '/api/v1/theaters/ugc/25\\26/image/1',
    `${path}?token=x`,
    `${path}#image`,
    `${path}/`,
    `${path}\n`,
    ` ${path}`,
    ...[
      '0',
      '-1',
      '+1',
      '01',
      '1.0',
      '1e3',
      '%31',
      '9007199254740992',
      '9'.repeat(400),
    ].map((revision) => `/api/v1/theaters/ugc/25/image/${revision}`),
  ])
    assert.equal(publicCinemaImageUrl(photo(url), ''), '', url)
})

test('public photo metadata rejects missing, fractional and out-of-range dimensions', () => {
  for (const invalid of [0, -1, 2721, 1.5, NaN, Infinity, undefined, '1200']) {
    for (const field of ['width', 'height']) {
      // Deliberately malformed wire metadata exercises runtime validation.
      const image = Object.assign(photo(), { [field]: invalid })
      assert.equal(publicCinemaImageUrl(image, ''), '')
    }
  }
  assert.equal(
    publicCinemaImageUrl(Object.assign(photo(), { url: null }), ''),
    '',
  )
})

test('photo sources offer only the reduced copies smaller than the photo', () => {
  const srcset = (width: number, base = '') =>
    publicCinemaImageSrcset({ url: path, width, height: 900 }, base)
  assert.equal(srcset(800), undefined)
  assert.equal(srcset(1200), `${path}/800 800w, ${path} 1200w`)
  assert.equal(srcset(1600), `${path}/800 800w, ${path} 1600w`)
  assert.equal(
    srcset(2720, 'https://api.example.test/'),
    [
      `https://api.example.test${path}/800 800w`,
      `https://api.example.test${path}/1600 1600w`,
      `https://api.example.test${path} 2720w`,
    ].join(', '),
  )
  assert.equal(publicCinemaImageSrcset(null, ''), undefined)
  assert.equal(srcset(2721), undefined)
  const preview = (width: number) =>
    publicCinemaPreviewImageUrl({ url: path, width, height: 900 }, '')
  assert.equal(preview(1600), path)
  assert.equal(preview(2720), `${path}/1600`)
  assert.equal(publicCinemaPreviewImageUrl(null, ''), '')
})

test('photo sizes account for the width object-cover needs to fill the box height', () => {
  const image = { url: path, width: 1600, height: 900 }
  assert.equal(
    cinemaHeroImageSizes(image),
    '(min-width: 1440px) max(1356px, 676px), (min-width: 1024px) max(100vw - 84px, 676px), max(100vw - 36px, 463px)',
  )
  assert.equal(
    cinemaCardImageSizes(image),
    '(min-width: 1024px) max(min(33vw, 443px), 228px), (min-width: 640px) max(50vw, 228px), max(85vw, 200px)',
  )
})

const page = await readFile(
  new URL('../app/pages/cinema/[slug].vue', import.meta.url),
  'utf8',
)
const script = page.slice(
  page.indexOf('const cinemaImageUrl ='),
  page.indexOf('const canonicalUrl ='),
)
assert.ok(script.includes('onMounted(checkCinemaImage)'))
const compiled = ts.transpileModule(
  `${script}\nreturn { cinemaImageUrl, cinemaImage, failedCinemaImageUrl, hasCinemaImage, onCinemaImageError, checkCinemaImage }`,
  {
    compilerOptions: {
      target: ts.ScriptTarget.ES2022,
      module: ts.ModuleKind.CommonJS,
    },
  },
).outputText

interface TestImage {
  complete: boolean
  naturalWidth: number
  getAttribute: (name: string) => string | null
}
interface HeaderState {
  cinemaImageUrl: ComputedRef<string>
  cinemaImage: Ref<TestImage | null>
  failedCinemaImageUrl: Ref<string>
  hasCinemaImage: ComputedRef<boolean>
  onCinemaImageError: (event: { target: TestImage | null }) => void
  checkCinemaImage: () => void
}

// Execute the actual page's image state/functions with Vue reactivity, not a duplicate state machine.
function header(t: TestContext, image: PublicTheaterImage | null = photo()) {
  const response = ref({ theater: { image } })
  const mounted: (() => void)[] = []
  const scope = effectScope()
  t.after(() => scope.stop())
  const state: HeaderState = scope.run(() =>
    new Function(
      'computed',
      'ref',
      'watch',
      'onMounted',
      'response',
      'config',
      'publicCinemaImageUrl',
      compiled,
    )(
      computed,
      ref,
      watch,
      (callback: () => void) => mounted.push(callback),
      response,
      { apiBase: 'http://ssr-private.invalid', public: { apiBase: '' } },
      publicCinemaImageUrl,
    ),
  )
  return {
    ...state,
    response,
    mount: () => mounted.forEach((callback) => callback()),
  }
}
const element = (
  url: string,
  complete = true,
  naturalWidth = 1200,
): TestImage => ({
  complete,
  naturalWidth,
  getAttribute: (name) => (name === 'src' ? url : null),
})

test('null or invalid photos render fallback; loading reserves readable photo state without a readiness loader', (t) => {
  const state = header(t, null)
  assert.equal(state.hasCinemaImage.value, false)
  state.response.value.theater.image = photo()
  assert.equal(state.cinemaImageUrl.value, path)
  assert.equal(state.hasCinemaImage.value, true)
  state.cinemaImage.value = element(path, false, 0)
  state.mount()
  assert.equal(state.hasCinemaImage.value, true)
  state.response.value.theater.image = photo(
    '/api/v1/admin/theaters/ugc/25/image/1',
  )
  assert.equal(state.hasCinemaImage.value, false)
})

test('current image failure stays local and a new revision resets it; late old errors cannot hide replacement', async (t) => {
  const state = header(t)
  const old = element(path, true, 0)
  state.onCinemaImageError({ target: old })
  assert.equal(state.failedCinemaImageUrl.value, path)
  assert.equal(state.hasCinemaImage.value, false)
  state.response.value.theater.image = photo()
  assert.equal(state.hasCinemaImage.value, false)
  const replacement = `${path.slice(0, -1)}2`
  state.response.value.theater.image = photo(replacement)
  assert.equal(state.failedCinemaImageUrl.value, '')
  assert.equal(state.hasCinemaImage.value, true)
  state.onCinemaImageError({ target: old })
  state.cinemaImage.value = old
  await nextTick()
  assert.equal(state.hasCinemaImage.value, true)
  state.cinemaImage.value = element(replacement)
  state.mount()
  assert.equal(state.hasCinemaImage.value, true)
  state.onCinemaImageError({ target: element(replacement, true, 0) })
  assert.equal(state.hasCinemaImage.value, false)
  state.response.value.theater.image = null
  assert.equal(state.hasCinemaImage.value, false)
  state.response.value.theater.image = photo()
  assert.equal(state.hasCinemaImage.value, true)
})

test('mount detects a failed SSR image whose error preceded hydration, but not pending or successful images', (t) => {
  for (const [complete, naturalWidth, visible] of [
    [true, 0, false],
    [false, 0, true],
    [true, 1200, true],
  ] as const) {
    const state = header(t)
    state.cinemaImage.value = element(path, complete, naturalWidth)
    state.mount()
    assert.equal(state.hasCinemaImage.value, visible)
  }
})

test('a replaced element already complete with zero width also enters fallback', async (t) => {
  const state = header(t)
  const next = '/api/v1/theaters/mk2/0004/image/3'
  state.response.value.theater.image = photo(next)
  state.cinemaImage.value = element(next, true, 0)
  await nextTick()
  assert.equal(state.hasCinemaImage.value, false)
  assert.equal(state.failedCinemaImageUrl.value, next)
})

test('header source guards full-width photo/illustrated fallback, responsive address/statistics actions, SEO and programme controls', () => {
  const headerMarkup = page.slice(
    page.indexOf('<header'),
    page.indexOf('</header>'),
  )
  assert.match(
    headerMarkup,
    /<div\s+class="relative flex min-w-0 overflow-hidden p-5 lg:p-8"/,
  )
  for (const value of [
    'min-h-[240px]',
    'lg:min-h-[380px]',
    'items-end',
    'min-h-[200px] items-center',
    'lg:min-h-[288px]',
    'v-if="!hasCinemaImage"',
    '<Clapperboard',
    'shadow-[8px_8px_0_#27272a]',
    'variant="hero"',
    "hasCinemaImage ? 'text-white' : 'text-ink'",
    'object-[center_40%]',
    'text-[2.125rem]',
    'lg:text-[3.75rem]',
    '-top-10',
    'rgba(39,39,42,0.82)_calc(100%_-_4rem)',
    'overflow-wrap:anywhere',
  ])
    assert.ok(headerMarkup.includes(value), value)
  assert.doesNotMatch(
    headerMarkup,
    /bg-ink\/60|sm:grid-cols-2|lg:grid-cols-|border-l-2/,
  )
  const desktopAddress = headerMarkup.match(
    /<p\s+v-if="displayLocation.address \|\| response.theater.city"[\s\S]*?<\/p>/,
  )?.[0]
  assert.ok(desktopAddress)
  assert.match(desktopAddress, /hidden[^"\n]*lg:block/)
  assert.match(
    desktopAddress,
    /displayLocation.address\s*\? \[displayLocation.address, displayLocation.locality\]/,
  )
  assert.match(desktopAddress, /: formatCinemaCity\(response.theater.city\)/)
  assert.match(
    headerMarkup,
    /<p\s+v-if="response.theater.city"[^>]*class="[^"\n]*lg:hidden"[\s\S]*?formatCinemaCity\(response.theater.city\)/,
  )
  const mobileStripStart = headerMarkup.indexOf(
    'class="flex items-center gap-4 border-t-2 border-ink',
  )
  assert.ok(mobileStripStart > 0)
  const mobileStrip = headerMarkup.slice(mobileStripStart)
  assert.match(mobileStrip, /class="[^"\n]*lg:hidden"/)
  const details = headerMarkup.slice(headerMarkup.indexOf('<dl'))
  assert.match(details, /class="min-w-0 flex-1"/)
  assert.match(details, /<span class="sr-only">Adresse<\/span>/)
  assert.match(
    details,
    /\[displayLocation.address, displayLocation.locality\]\.filter\(Boolean\)\.join\(' '\)/,
  )
  assert.equal((headerMarkup.match(/border-t-2/g) || []).length, 1)
  const statisticsLinks = [
    ...headerMarkup.matchAll(
      /<NuxtLink\b[^>]*aria-label="Statistiques"[^>]*>[\s\S]*?<\/NuxtLink>/g,
    ),
  ]
  assert.equal(statisticsLinks.length, 2)
  assert.ok(statisticsLinks[0]!.index! < mobileStripStart)
  assert.match(
    headerMarkup,
    /absolute bottom-8 right-8 hidden items-center gap-2 lg:flex/,
  )
  assert.ok(statisticsLinks[1]!.index! > mobileStripStart)
  assert.match(statisticsLinks[1]![0], /inline-flex size-11 shrink-0/)
  assert.match(headerMarkup, /ml-auto flex shrink-0 items-center gap-2/)
  assert.equal((headerMarkup.match(/<CinemaSelectionButton/g) || []).length, 2)
  assert.match(headerMarkup, /lg:pr-28/)
  for (const link of statisticsLinks) {
    assert.ok(
      link[0].includes(
        ":to=\"{ path: '/statistiques', query: { period: 'all', theater: [response.theater.id] } }\"",
      ),
    )
    assert.match(link[0], /title="Statistiques"/)
    assert.match(link[0], /focus-visible:outline-3/)
    assert.match(
      link[0],
      /<ChartNoAxesCombined :size="20" aria-hidden="true" \/>/,
    )
  }
  assert.match(page, /<section\s+class="mt-6 lg:mt-8"/)
  assert.match(headerMarkup, /<img\s+v-if="hasCinemaImage"/)
  for (const value of [
    ':key="cinemaImageUrl"',
    'ref="cinemaImage"',
    ':width="response.theater.image?.width"',
    ':height="response.theater.image?.height"',
    'alt=""',
    'aria-hidden="true"',
    'loading="eager"',
    'fetchpriority="high"',
    'decoding="async"',
    'referrerpolicy="no-referrer"',
  ])
    assert.ok(headerMarkup.includes(value), value)
  assert.equal((headerMarkup.match(/<h1\b/g) || []).length, 1)
  assert.match(
    headerMarkup,
    /v-if="displayLocation.address \|\| displayLocation.locality"/,
  )
  // Search snippets come from the shared cinema templates; the hero and
  // breadcrumb show the same display name, and shares get the cinema photo.
  assert.match(page, /cinemaSeoTitle\(response.value.theater.name/)
  assert.match(page, /cinemaSeoDescription\(\{/)
  assert.match(page, /:name="heroTheaterName"/)
  assert.match(page, /ogImage: seoImageUrl,/)
  assert.doesNotMatch(
    headerMarkup,
    /pageDescription|Programmation|available_dates\.length|itinéraire|indisponible|rounded-|truncate|line-clamp/,
  )
  assert.match(page, /description: pageDescription.value/)
  assert.match(page, /description: pageDescription,/)
  assert.match(page, /config.public.apiBase/)
  assert.doesNotMatch(page, /config.apiBase/)
  for (const control of [
    '<ShareButton',
    '<ShowtimeDateBar',
    '<ResultSettingMenu',
    '<ShowtimeResults',
    '<MovieCatalogControls',
    '<CinemaActivity',
    "viewQuery('activity')",
    'mergeOwnedQuery',
    'router.replace',
    'router.push',
  ])
    assert.ok(page.includes(control), control)
})

test('hero city recases only uppercase source labels without changing accents, separators or mixed casing', () => {
  for (const [source, expected] of [
    ['LILLE', 'Lille'],
    ['ÉVRY-COURCOURONNES', 'Évry-Courcouronnes'],
    ["L'HAŸ-LES-ROSES", "L'Haÿ-Les-Roses"],
    ['SAINT-OUEN-L’AUMÔNE', 'Saint-Ouen-L’Aumône'],
    ["Villeneuve-d'Ascq", "Villeneuve-d'Ascq"],
    ['Paris 15e', 'Paris 15e'],
    ['Le Touquet-Paris-Plage', 'Le Touquet-Paris-Plage'],
    ['', ''],
  ] as const)
    assert.equal(formatCinemaCity(source), expected)
  assert.match(page, /formatCinemaCity\(response.theater.city\)/)
})

test('hero location leaves out a locality the address already ends with', () => {
  const place = { postal_code: '37000', city: 'Tours' }
  assert.deepEqual(
    cinemaLocation({ address: '2, rue des Ursulines', ...place }),
    {
      address: '2, rue des Ursulines',
      locality: '37000 Tours',
    },
  )
  assert.deepEqual(
    cinemaLocation({ address: '2, rue des Ursulines 37000 TOURS', ...place }),
    { address: '2, rue des Ursulines 37000 TOURS', locality: '' },
  )
})

test('photos keep the framing of the stylesheet until a point is saved', () => {
  assert.equal(cinemaImagePosition(null), undefined)
  assert.equal(cinemaImagePosition(photo()), undefined)
  assert.equal(
    cinemaImagePosition({ ...photo(), focus: { x: 0, y: 100 } }),
    'object-position: 0% 100%',
  )
  for (const focus of [
    { x: -1, y: 0 },
    { x: 0, y: 101 },
    { x: 1.5, y: 0 },
  ])
    assert.equal(cinemaImagePosition({ ...photo(), focus }), undefined)
  assert.match(page, /object-\[center_40%\]/)
})
