import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import { renderToString } from '@vue/server-renderer'
import { computed, createSSRApp, defineComponent, h, type Component } from 'vue'
import ts from 'typescript'
import * as artEtEssai from '../app/utils/artEtEssai.ts'
import * as cinemaBrands from '../app/utils/cinemaBrands.ts'
import * as cinemaChains from '../app/utils/cinemaChains.ts'
import type { CinemaChain, Provider } from '../app/types/api.ts'

const require = createRequire(import.meta.url)
const source = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')
interface ComponentModule {
  default?: Component
}

// Render the actual SFCs with Nuxt's computed auto-import and bundled asset imports supplied locally.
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
            : require(id)
  new Function('require', 'exports', 'computed', compiled)(
    localRequire,
    exports,
    computed,
  )
  assert.ok(exports.default)
  return exports.default
}

const [TheaterName, BrandLogo, BrandedText] = await Promise.all(
  ['TheaterName', 'BrandLogo', 'BrandedText'].map(component),
)

async function render(
  name: string,
  provider: Provider,
  options: {
    decorative?: boolean
    logoClass?: string
    whiteLogo?: boolean
    variant?: 'inline' | 'hero'
    cinemaUrl?: string
    movieUrl?: string | null
    movieTitle?: string
    compact?: boolean
    theaterId?: string
    chain?: CinemaChain
  } = {},
) {
  const app = createSSRApp(TheaterName!, { name, provider, ...options })
  app.component('BrandLogo', BrandLogo!)
  app.component('BrandedText', BrandedText!)
  app.component(
    'NuxtLink',
    defineComponent({
      props: { to: String },
      setup(props, { slots }) {
        return () => h('a', { href: props.to }, slots.default?.())
      },
    }),
  )
  return renderToString(app)
}

test('film heading links the logo and the cinema name independently', async () => {
  const html = await render('Le Majestic', 'ugc', {
    cinemaUrl: '/cinema/ugc-46',
    movieUrl: 'https://www.ugc.fr/film.html?id=17747',
    movieTitle: 'Le Corset',
  })
  assert.match(
    html,
    /<a href="https:\/\/www\.ugc\.fr\/film\.html\?id=17747" target="_blank" rel="noopener noreferrer" aria-label="Voir Le Corset sur UGC"[^>]*><img /,
  )
  assert.match(html, /<a href="\/cinema\/ugc-46"[^>]*>Le Majestic<\/a>/)
  assert.equal((html.match(/<a /g) || []).length, 2)
  assert.doesNotMatch(html, /<a\b[^>]*>(?:(?!<\/a>).)*<a\b/s)

  const fallback = await render('Le Majestic', 'ugc', {
    cinemaUrl: '/cinema/ugc-46',
    movieUrl: null,
  })
  assert.equal((fallback.match(/<a /g) || []).length, 1)
  assert.match(fallback, /<a href="\/cinema\/ugc-46"[^>]*>Le Majestic<\/a>/)
})

test('compact attribution keeps text-height links with the same logo and cinema targets', async () => {
  const html = await render('Le Majestic', 'ugc', {
    cinemaUrl: '/cinema/ugc-46?view=activity',
    movieUrl: 'https://www.ugc.fr/film.html?id=17747',
    movieTitle: 'Le Corset',
    compact: true,
  })
  assert.match(html, /^<span class="max-w-full flex w-fit items-start gap-1">/)
  assert.match(
    html,
    /<a href="https:\/\/www\.ugc\.fr\/film\.html\?id=17747" target="_blank" rel="noopener noreferrer" aria-label="Voir Le Corset sur UGC"[^>]*><img /,
  )
  assert.match(
    html,
    /<a href="\/cinema\/ugc-46\?view=activity"[^>]*>Le Majestic<\/a>/,
  )
  assert.equal((html.match(/<a /g) || []).length, 2)
  assert.doesNotMatch(html, /min-h-|inline-flex/)

  const fallback = await render('Le Majestic', 'ugc', {
    cinemaUrl: '/cinema/ugc-46?view=activity',
    movieUrl: null,
    compact: true,
  })
  assert.equal((fallback.match(/<a /g) || []).length, 1)
  assert.match(fallback, /<span class="shrink-0"><img [^>]*alt="UGC"/)
  assert.doesNotMatch(fallback, /min-h-|inline-flex/)
})

test('a known source film keeps its logo link where the name opens no cinema page', async () => {
  for (const compact of [false, true]) {
    const html = await render('Le Majestic', 'ugc', {
      movieUrl: 'https://www.ugc.fr/film.html?id=17747',
      movieTitle: 'Le Corset',
      compact,
    })
    assert.match(
      html,
      /<a href="https:\/\/www\.ugc\.fr\/film\.html\?id=17747" target="_blank" rel="noopener noreferrer" aria-label="Voir Le Corset sur UGC"[^>]*><img /,
    )
    assert.equal((html.match(/<a /g) || []).length, 1)
    assert.match(html, /<span class="min-w-0[^"]*">Le Majestic<\/span>/)
  }
})

test('every film-at-a-cinema attribution links the logo to the source film and the name to the cinema', async () => {
  // Search rows select their showtime on tap: there only the small logo links
  // out, and the details panel links the cinema.
  const selectable = new Set([
    'components/ShowtimeResultLine.vue',
    'components/ShowtimeResultBox.vue',
  ])
  for (const path of [
    'pages/film/[slug].vue',
    'components/ActivityTimeline.vue',
    'components/HomeCinemaActivity.vue',
    'components/HomeWatchlist.vue',
    'components/ShowtimeInspector.vue',
    ...selectable,
  ]) {
    const value = await source(path)
    // Lazy up to the self-closing end: class variants may contain ">".
    const tags = value.match(/<TheaterName\b.*?\/>/gs) ?? []
    assert.ok(tags.length > 0, path)
    for (const tag of tags) {
      if (selectable.has(path)) {
        assert.doesNotMatch(tag, /:cinema-url=/, path)
        // Only the logo link rises above the row's selection button.
        assert.match(tag, /class="\[&>a\]:relative \[&>a\]:z-20"/, path)
      } else assert.match(tag, /:cinema-url=/, path)
      assert.match(tag, /:movie-url=/, path)
      assert.match(tag, /:movie-title=/, path)
    }
    // A cinema link around the whole name would swallow the logo link.
    assert.doesNotMatch(value, /<NuxtLink\b[^>]*>\s*<TheaterName\b/s, path)
  }
})

test('Cinewest theater names get one provider logo and preserve actual source names', async () => {
  for (const name of [
    'Cinéma GALAXY',
    'Étoile Cinémas',
    'Les Toiles du Moun',
    'Cinéma Liberté',
    'Capitole Studios',
  ]) {
    const html = await render(name, 'cinewest')
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.match(html, /cinewest_logo\.svg/)
    assert.match(html, /alt="Cinewest"/)
    assert.ok(html.includes(` ${name}</span>`), html)
    assert.doesNotMatch(html, /class="sr-only"/)
  }
})

test('Cinewest already in the name keeps its text without duplicate logos or accessible brand names', async () => {
  for (const name of [
    'Cinewest Le Lido',
    'Cinéma Cinewest',
    'CINEWEST GALAXY',
  ]) {
    const html = await render(name, 'cinewest')
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.match(html, /alt(?:="")? aria-hidden="true"/)
    assert.ok(html.includes(` ${name}</span>`))
    assert.doesNotMatch(html, /alt="Cinewest"/)
  }
  const decorative = await render('Cinéma GALAXY', 'cinewest', {
    decorative: true,
  })
  assert.match(decorative, /^<span aria-hidden="true">/)
  assert.match(decorative, /alt(?:="")? aria-hidden="true"/)
})

const providers = {
  ugc: 'UGC',
  cgr: 'CGR Cinémas',
  kinepolis: 'Kinepolis',
  pathe: 'Pathé',
  megarama: 'Megarama',
  cineville: 'Cinéville',
  mk2: 'MK2',
  cinewest: 'Cinewest',
  grandecran: 'Grand Ecran',
  noecinemas: 'Noé Cinémas',
  veo: 'Véo Cinémas',
  majestic: 'Majestic Cinémas',
  cineode: 'Cinéode',
  cinemovida: 'Ciné-Movida',
  ocine: 'Ociné',
} satisfies Record<Provider, string>

// SAFETY: providers is a local literal exhaustively checked against Record<Provider, string> above.
const providerKeys = Object.keys(providers) as Provider[]

test('on an image, only logos without their own background turn white', async () => {
  const cutOut: Provider[] = ['ugc', 'mk2', 'cinewest', 'cineode', 'cinemovida']
  for (const provider of providerKeys) {
    const html = await render('Le Grand Palace', provider, { whiteLogo: true })
    assert.equal(
      /brightness-0 invert/.test(html),
      cutOut.includes(provider),
      provider,
    )
    assert.doesNotMatch(await render('Le Grand Palace', provider), /invert/)
  }
})

test('hero uses one white logo tile and a separate full source name for every provider', async () => {
  const name = 'Cinéma de la très longue avenue des Lumières '.repeat(6).trim()
  for (const provider of providerKeys) {
    const html = await render(name, provider, { variant: 'hero' })
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.match(html, /mb-4 flex max-w-full/)
    assert.match(html, /border-2 border-ink bg-white p-2/)
    assert.match(
      html,
      provider === 'cinemovida'
        ? /h-20 w-20 lg:h-24 lg:w-24/
        : provider === 'ocine'
          ? /h-20 w-28 lg:h-24 lg:w-32/
          : /h-\[52px\] w-\[130px\] lg:h-14 lg:w-36/,
    )
    assert.match(
      html,
      provider === 'cinemovida' || provider === 'ocine'
        ? /object-contain h-full w-full/
        : /object-contain h-8 lg:h-9/,
    )
    assert.ok(html.includes(`alt="${providers[provider]}"`), html)
    assert.ok(html.includes(`[overflow-wrap:anywhere]">${name}</span>`), html)
    assert.doesNotMatch(html, /truncate|line-clamp/)
    if (provider === 'grandecran') assert.match(html, /<img[^>]*bg-ink/)
  }
})

test('hero retains nonduplicated accessible branding and inline remains the default', async () => {
  for (const provider of providerKeys) {
    const name = `${providers[provider]} Centre`
    const hero = await render(name, provider, { variant: 'hero' })
    assert.match(hero, /alt(?:="")? aria-hidden="true"/)
    assert.ok(hero.includes(`>${name}</span>`), hero)
    const decorative = await render(name, provider, {
      variant: 'hero',
      decorative: true,
    })
    assert.match(decorative, /^<span class="block" aria-hidden="true">/)
    assert.equal(
      await render(name, provider),
      await render(name, provider, { variant: 'inline' }),
    )
  }
})

for (const provider of providerKeys) {
  const asset =
    provider === 'veo'
      ? 'veocinema_logo.svg'
      : provider === 'mk2' ||
          provider === 'ugc' ||
          provider === 'cinewest' ||
          provider === 'majestic' ||
          provider === 'cineode' ||
          provider === 'cinemovida' ||
          provider === 'ocine'
        ? `${provider}_logo.svg`
        : provider === 'grandecran'
          ? 'grand_ecran_logo_small.webp'
          : provider === 'noecinemas'
            ? 'noe_cinema_logo_small.webp'
            : `${provider}_logo_small.webp`
  test(`${provider}: provider logo is unique and source name stays exact with or without its brand`, async () => {
    for (const name of [
      'Cinéma GALAXY',
      `Le ${providers[provider]} Centre`,
      `${providers[provider]} ${providers[provider]}`,
    ]) {
      const html = await render(name, provider)
      assert.equal((html.match(/<img /g) || []).length, 1)
      assert.ok(html.includes(asset), html)
      assert.ok(html.includes(` ${name}</span>`), html)
      assert.doesNotMatch(html, /class="sr-only"/)
      if (name === 'Cinéma GALAXY')
        assert.ok(html.includes(`alt="${providers[provider]}"`), html)
      else assert.match(html, /alt(?:="")? aria-hidden="true"/)
    }
  })

  test(`${provider}: other brand and format tokens cannot select extra logos; decorative and classes work`, async () => {
    const otherBrand = provider === 'ugc' ? 'CGR' : 'UGC'
    const name = `Le ${otherBrand} IMAX Dolby 4DX ScreenX 3D`
    const html = await render(name, provider)
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.ok(html.includes(asset), html)
    assert.ok(html.includes(`alt="${providers[provider]}"`), html)
    assert.ok(html.includes(` ${name}</span>`), html)
    const decorative = await render(name, provider, {
      decorative: true,
      logoClass: 'brightness-0 invert',
    })
    assert.match(decorative, /^<span aria-hidden="true">/)
    assert.match(decorative, /alt(?:="")? aria-hidden="true"/)
    assert.match(decorative, /brightness-0 invert/)
    assert.equal((decorative.match(/<img /g) || []).length, 1)
  })
}

test('brand detection folds accents and case but never matches a partial name token', async () => {
  for (const provider of providerKeys) {
    for (const name of [
      `Le ${providers[provider].toUpperCase()} Centre`,
      `(${provider}) Centre`,
      `${providers[provider].normalize('NFD')} Centre`,
    ]) {
      const html = await render(name, provider)
      assert.match(html, /alt(?:="")? aria-hidden="true"/)
      assert.ok(html.includes(` ${name}</span>`), html)
    }
    for (const name of [
      `${provider}ville`,
      `é${provider}`,
      `${provider}_centre`,
      `${provider}2`,
    ]) {
      const html = await render(name, provider)
      assert.ok(html.includes(`alt="${providers[provider]}"`), html)
    }
  }
})

test('Grand Ecran multi-word names preserve accents, locations and one accessible brand', async () => {
  for (const name of [
    'Grand Ecran Langon',
    'Grand Écran Vichy',
    'GRAND ÉCRAN Montaigu-Vendée',
    'Grand E\u0301cran La Chapelle-sur-Erdre',
    'Grand  Ecran',
  ]) {
    const html = await render(name, 'grandecran')
    assert.equal((html.match(/<img /g) || []).length, 1)
    assert.match(html, /grand_ecran_logo_small\.webp/)
    assert.match(html, /alt(?:="")? aria-hidden="true"/)
    assert.match(html, /bg-ink/)
    assert.ok(html.includes(` ${name}</span>`), html)
  }
  for (const name of [
    'Grand Ecranville',
    'éGrand Ecran',
    'Grand Ecran_centre',
    'Grand Ecran2',
    'Le Club',
  ]) {
    assert.match(await render(name, 'grandecran'), /alt="Grand Ecran"/)
  }
})

test('all public theater-name surfaces supply provider metadata, while timeline movies keep generic text', async () => {
  for (const path of [
    'components/CinemaDirectoryRow.vue',
    'components/CinemaPickerDialog.vue',
    'pages/recherche.vue',
    'pages/cinema/[slug].vue',
    'pages/ville/[slug]/index.vue',
    'pages/film/[slug].vue',
    'components/ShowtimeResultLine.vue',
    'components/ShowtimeResultBox.vue',
    'components/TimelineMatrix.vue',
    'components/CinemaTheaterMap.client.vue',
  ]) {
    const value = await source(path)
    assert.match(value, /<TheaterName[^>]*:provider=/, path)
    assert.doesNotMatch(
      value,
      /<BrandedText :text="(?:theater\.name|result\.theaterName|selected\.theater\.name)"/,
      path,
    )
    assert.doesNotMatch(value, /<TheaterName[^>]*\bplain\b/, path)
  }
  const picker = await source('components/CinemaPickerDialog.vue')
  assert.match(picker, /:provider="row\.theater\.provider"/)
  assert.match(picker, /:provider="theater\.provider"/)
  const timeline = await source('components/TimelineMatrix.vue')
  assert.match(
    timeline,
    /<BrandedText\s+v-if="mode === 'theater'"\s+:text="item\.showtime\.movie\.title"/,
  )
  assert.match(timeline, /<BrandedText v-else :text="row\.label"/)
})

test('a cinema of a known brand shows its brand, others their classification or a neutral logo', async () => {
  const branded = await render("L'Arlequin", 'ticketingcine', {
    theaterId: 'ticketingcine-EMS0820',
    movieUrl: 'https://example.test/film',
    movieTitle: 'Film',
    cinemaUrl: '/cinema/arlequin',
  })
  assert.match(branded, /dulac_logo\.svg/)
  // The film link still names the site it opens.
  assert.match(branded, /Voir Film sur TicketingCiné/)
  const classified = await render('Le Balzac', 'scare', {
    theaterId: 'scare-1000035',
  })
  assert.match(classified, /art_et_essai_logo_small\.svg/)
  assert.match(classified, /alt="Cinéma classé Art et Essai"/)
  const onImage = await render('Le Balzac', 'scare', {
    theaterId: 'scare-1000035',
    whiteLogo: true,
  })
  assert.match(onImage, /art_et_essai_logo_small_white\.svg/)
  assert.doesNotMatch(onImage, /invert/)
  // The frame of the cinema page has room for the full-length badge.
  const classifiedHero = await render('Le Balzac', 'scare', {
    theaterId: 'scare-1000035',
    variant: 'hero',
  })
  assert.match(classifiedHero, /art_et_essai_logo\.svg/)
  const neutral = await render('Le Grand Rex', 'cotecine', {
    theaterId: 'cotecine-577',
  })
  assert.match(neutral, /cinema_logo\.svg/)
  assert.doesNotMatch(neutral, /alt="[^"]/)
  // The chain groups classified and other cinemas.
  const group = await render('Cinémas indépendants', 'ticketingcine', {
    chain: 'independants',
  })
  assert.match(group, /cinema_logo\.svg/)
  const chain = await render('Le Grand Club', 'ticketingcine', {
    chain: 'grandclub',
  })
  assert.match(chain, /grandclub_logo\.svg/)
  assert.match(chain, /alt(?:="")? /)
  const hero = await render('Cineplanet Alès', 'webedia', {
    theaterId: 'webedia-P3010',
    variant: 'hero',
  })
  assert.match(hero, /cineplanet_logo\.svg/)
  assert.match(hero, /h-20 w-20/)
})
