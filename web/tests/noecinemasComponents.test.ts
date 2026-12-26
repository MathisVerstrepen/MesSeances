import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import { renderToString } from '@vue/server-renderer'
import { computed, createSSRApp, type Component } from 'vue'
import ts from 'typescript'
import * as artEtEssai from '../app/utils/artEtEssai.ts'
import * as cinemaBrands from '../app/utils/cinemaBrands.ts'
import * as cinemaChains from '../app/utils/cinemaChains.ts'
import { safeBookingUrl } from '../app/utils/bookingUrl.ts'

const source = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')
const require = createRequire(import.meta.url)
interface ComponentModule {
  default?: Component
}
interface RenderProps {
  brand?: string
  variant?: string
  decorative?: boolean
  text?: string
  name?: string
  provider?: string
  url?: string | null
  showtimeId?: string | null
  theaterId?: string | null
}
async function component(name: string): Promise<Component> {
  const { descriptor } = parse(await source(`components/${name}.vue`))
  const script = compileScript(descriptor, { id: name, inlineTemplate: true })
  const compiled = ts.transpileModule(script.content, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
    },
  }).outputText
  const exports: ComponentModule = {}
  const localRequire = (id: string) =>
    id.startsWith('~/assets/')
      ? { __esModule: true, default: id }
      : id === '~/utils/artEtEssai'
        ? artEtEssai
        : id === '~/utils/cinemaBrands'
          ? cinemaBrands
          : id === '~/utils/cinemaChains'
            ? cinemaChains
            : id === '~/utils/bookingUrl'
              ? { safeBookingUrl }
              : require(id)
  new Function('require', 'exports', 'computed', compiled)(
    localRequire,
    exports,
    computed,
  )
  assert.ok(exports.default)
  return exports.default
}
const [BrandLogo, BrandedText, TheaterName, BookingLink] = await Promise.all(
  ['BrandLogo', 'BrandedText', 'TheaterName', 'BookingLink'].map(component),
)
async function render(root: Component, props: RenderProps) {
  const app = createSSRApp(root, props)
  app.component('BrandLogo', BrandLogo!)
  app.component('BrandedText', BrandedText!)
  return renderToString(app)
}

test('Noé logo variants retain accessible brand names', async () => {
  for (const variant of ['inline', 'display']) {
    const html = await render(BrandLogo!, { brand: 'Noé Cinémas', variant })
    assert.match(html, /noe_cinema_logo_small\.webp\?no-inline/)
    assert.match(html, /alt="Noé Cinémas"/)
  }
  assert.match(
    await render(BrandLogo!, { brand: 'Noé Cinémas', decorative: true }),
    /alt(?:="")? aria-hidden="true"/,
  )
  assert.match(
    await source('pages/credits.vue'),
    /brand: 'Noé Cinémas',\s*name: 'Noé Cinémas',\s*url: 'https:\/\/www\.noecinemas\.com\/'/,
  )
})

test('Noé text recognition uses full accented or unaccented names and preserves location/source text', async () => {
  for (const name of [
    'Noé Cinémas',
    'Noe Cinemas',
    'NOÉ CINÉMAS',
    'Noé Cinémas'.normalize('NFD'),
    'Noe  Cinemas',
  ]) {
    const text = `Cinéma ${name} L'Aigle`
    const html = await render(BrandedText!, { text })
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.match(html, /noe_cinema_logo_small/)
    assert.ok(html.includes('class="sr-only"'))
    const theater = await render(TheaterName!, {
      name: text,
      provider: 'noecinemas',
    })
    assert.equal((theater.match(/<img /g) || []).length, 1)
    assert.match(theater, /alt(?:="")? aria-hidden="true"/)
    assert.ok(theater.includes(name))
  }
  for (const name of [
    'Noe Cinemascope',
    'éNoe Cinemas',
    'Noe Cinemas_centre',
    'Noe Cinemas2',
    'Le Club',
  ]) {
    assert.doesNotMatch(await render(BrandedText!, { text: name }), /<img /)
    assert.match(
      await render(TheaterName!, { name, provider: 'noecinemas' }),
      /alt="Noé Cinémas"/,
    )
  }
})

test('Noé BookingLink renders safe new-tab link or unavailable text, never unsafe href', async () => {
  const url = 'https://achat.cinema-laigle.com/reserver/r/19'
  const props = {
    url,
    provider: 'noecinemas',
    showtimeId: `noecinemas-showing-P8088-${'a'.repeat(64)}`,
    theaterId: 'noecinemas-P8088',
  }
  const html = await render(BookingLink!, props)
  assert.match(
    html,
    /href="https:\/\/achat\.cinema-laigle\.com\/reserver\/r\/19"/,
  )
  assert.match(html, /target="_blank" rel="noopener noreferrer"/)
  assert.match(
    html,
    /aria-label="Réserver sur Noé Cinémas, ouverture dans un nouvel onglet"/,
  )
  for (const overrides of [
    { url: `${url}?relay=1` },
    { theaterId: 'noecinemas-B0181' },
    { showtimeId: null },
    { provider: 'cgr' },
    { url: null },
  ]) {
    const unavailable = await render(BookingLink!, { ...props, ...overrides })
    assert.doesNotMatch(unavailable, /href=/)
    assert.match(unavailable, /aria-disabled="true"/)
    assert.match(unavailable, /Réservation indisponible/)
  }
})

test('Noé follows Grand Ecran throughout admin, latest-run, map and labels', async () => {
  for (const page of [
    'utils/adminSyncScheduleTargets.ts',
    'pages/admin/theater-locations.vue',
  ]) {
    const value = await source(page)
    assert.match(value, /noecinemas: 'Noé Cinémas'/)
    if (page.startsWith('utils/'))
      assert.match(
        value,
        /ADMIN_SYNC_SCHEDULE_PROVIDERS = \[\s*'ugc',\s*'kinepolis',\s*'pathe',\s*'cgr',\s*'megarama',\s*'cineville',\s*'mk2',\s*'cinewest',\s*'grandecran',\s*'noecinemas',\s*'veo',\s*'majestic',\s*'cineode',\s*'cinemovida',\s*'ocine',\s*'ticketingcine',\s*'scare',\s*'webedia',\s*'cotecine',\s*'cinedigital',\s*'notrebilletterie',\s*'cinemasites',\s*'arinasoft',?\s*\] as const/,
      )
  }
  assert.match(
    await source('utils/adminCinemaFilters.ts'),
    /noecinemas: 'Noé Cinémas'/,
  )
  const schedules = await source('utils/adminSyncScheduleTargets.ts')
  assert.match(schedules, /noecinemas: 'Noé Cinémas'/)
  assert.match(schedules, /'grandecran',\s*'noecinemas',\s*'veo'/)
  assert.match(
    await source('components/CinemaTheaterMap.client.vue'),
    /'noecinemas',\s+THEATER_PROVIDER_COLORS\.noecinemas/,
  )
})
