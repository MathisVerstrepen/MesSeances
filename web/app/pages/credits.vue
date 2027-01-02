<script setup lang="ts">
import { absoluteSiteUrl } from '~/utils/siteUrl'

type CreditBrand =
  | 'UGC'
  | 'CGR'
  | 'MEGARAMA'
  | 'CINEVILLE'
  | 'MK2'
  | 'CINEWEST'
  | 'Grand Ecran'
  | 'Noé Cinémas'
  | 'Véo Cinémas'
  | 'Majestic Cinémas'
  | 'Cinéode'
  | 'Ciné-Movida'
  | 'Ociné'
  | 'Utopia'
  | 'Confluences'
  | 'Cineplanet'
  | 'Cinéparadis'
  | 'Dulac Cinémas'
  | 'Le Grand Club'
  | 'TicketingCiné'
  | 'SCARE'
  | 'IMAX'
  | 'KINEPOLIS'
  | 'PATHE'
  | 'DOLBY'
  | 'SCREENX'
  | 'LASER_ULTRA'
  | '4DX'
  | 'ICE'
  | 'INFINITY_VISION'

interface Credit {
  brand: CreditBrand
  name: string
  // Name of the mark when the card title says more than that.
  trademark?: string
  url: string
}

interface CartographyCredit {
  name: string
  role: string
  url: string
}

const creditSections: Array<{
  id: 'operators' | 'technologies'
  title: string
  credits: Credit[]
}> = [
  {
    id: 'operators',
    title: 'Exploitants',
    credits: [
      { brand: 'UGC', name: 'UGC', url: 'https://www.ugc.fr/' },
      { brand: 'KINEPOLIS', name: 'Kinepolis', url: 'https://kinepolis.fr/' },
      { brand: 'PATHE', name: 'Pathé', url: 'https://www.pathe.fr/' },
      { brand: 'CGR', name: 'CGR Cinémas', url: 'https://www.cgrcinemas.fr/' },
      { brand: 'MEGARAMA', name: 'Megarama', url: 'https://www.megarama.fr/' },
      {
        brand: 'CINEVILLE',
        name: 'Cinéville',
        url: 'https://www.cineville.fr/',
      },
      { brand: 'MK2', name: 'MK2', url: 'https://www.mk2.com/' },
      { brand: 'CINEWEST', name: 'Cinewest', url: 'https://www.cinewest.fr/' },
      {
        brand: 'Grand Ecran',
        name: 'Grand Ecran',
        url: 'https://www.grandecran.fr/',
      },
      {
        brand: 'Noé Cinémas',
        name: 'Noé Cinémas',
        url: 'https://www.noecinemas.com/',
      },
      {
        brand: 'Véo Cinémas',
        name: 'Véo Cinémas',
        url: 'https://veocinemas.fr',
      },
      {
        brand: 'Majestic Cinémas',
        name: 'Majestic Cinémas',
        url: 'https://www.majestic-cinemas.com/',
      },
      {
        brand: 'Cinéode',
        name: 'Cinéode',
        url: 'https://www.cineode.fr/',
      },
      {
        brand: 'Ciné-Movida',
        name: 'Ciné-Movida',
        url: 'https://www.cine-movida.com/',
      },
      {
        brand: 'Ociné',
        name: 'Ociné',
        url: 'https://www.ocine.fr',
      },
      {
        brand: 'Utopia',
        name: 'Utopia',
        url: 'https://www.cinemas-utopia.org/',
      },
      {
        brand: 'Confluences',
        name: 'Cinéma Confluences',
        url: 'https://www.cinema-confluences.com/',
      },
      {
        brand: 'Cineplanet',
        name: 'Cineplanet',
        url: 'https://cineplanet.fr/',
      },
      {
        brand: 'Cinéparadis',
        name: 'Cinéparadis',
        url: 'https://www.cineparadis.fr/',
      },
      {
        brand: 'Dulac Cinémas',
        name: 'Dulac Cinémas',
        url: 'https://www.dulaccinemas.com/',
      },
      {
        brand: 'Le Grand Club',
        name: 'Le Grand Club',
        url: 'https://www.cinemas-legrandclub.fr/',
      },
      {
        brand: 'TicketingCiné',
        name: 'TicketingCiné (cinémas indépendants)',
        trademark: 'TicketingCiné',
        url: 'https://www.ticketingcine.com/',
      },
      {
        brand: 'SCARE',
        name: 'SCARE, Programmation des cinémas indépendants (Licence Ouverte)',
        trademark: 'SCARE',
        url: 'https://datacinesindes.fr/datasets/programmation-cinemas',
      },
    ],
  },
  {
    id: 'technologies',
    title: 'Technologies',
    credits: [
      { brand: 'IMAX', name: 'IMAX', url: 'https://www.imax.com/' },
      { brand: 'DOLBY', name: 'Dolby', url: 'https://www.dolby.com/' },
      {
        brand: 'SCREENX',
        name: 'ScreenX',
        url: 'https://kinepolis.fr/screenx/',
      },
      {
        brand: 'LASER_ULTRA',
        name: 'Laser ULTRA by Kinepolis',
        url: 'https://kinepolis.fr/laser-ultra/',
      },
      { brand: '4DX', name: '4DX', url: 'https://kinepolis.fr/4dx/' },
      { brand: 'ICE', name: 'ICE', url: 'https://www.icetheaters.com/' },
      {
        brand: 'INFINITY_VISION',
        name: 'Infinity Vision',
        url: 'https://www.infinityvisiontickets.com/',
      },
    ],
  },
]

const cartographyCredits: CartographyCredit[] = [
  {
    name: 'OpenFreeMap',
    role: 'Styles et ressources cartographiques',
    url: 'https://openfreemap.org/',
  },
  {
    name: 'OpenMapTiles',
    role: 'Technologie cartographique',
    url: 'https://openmaptiles.org/',
  },
  {
    name: 'OpenStreetMap contributors',
    role: 'Données cartographiques',
    url: 'https://www.openstreetmap.org/copyright',
  },
]

const config = useRuntimeConfig()
const pageTitle = 'Crédits - MesSeances'
const pageDescription =
  'Consultez les sources, technologies, marques et données cartographiques utilisées par MesSeances.'
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/credits')

useSeoMeta({
  title: pageTitle,
  description: pageDescription,
  robots: 'noindex,follow',
  ogTitle: pageTitle,
  ogDescription: pageDescription,
  ogUrl: canonicalUrl,
  ogType: 'website',
})
useHead({ link: [{ rel: 'canonical', href: canonicalUrl }] })
</script>

<template>
  <StaticPageLayout eyebrow="Attributions · Sources" title="Crédits">
    <div
      class="mx-auto max-w-[1440px] px-4 py-6 sm:px-6 sm:py-14 lg:px-10 lg:py-16"
    >
      <section
        class="tmdb-panel grid border-2 border-ink bg-surface shadow-[7px_7px_0_#27272a] lg:grid-cols-[minmax(18rem,0.8fr)_minmax(0,1.2fr)]"
        aria-labelledby="tmdb-heading"
      >
        <a
          href="https://www.themoviedb.org"
          class="flex min-h-40 items-center justify-center border-b-2 border-ink p-6 hover:bg-[#f1efe8] focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent focus-visible:ring-inset sm:min-h-48 sm:p-8 lg:border-b-0 lg:border-r-2"
          target="_blank"
          rel="noopener noreferrer"
          aria-label="Site officiel The Movie Database (TMDB), ouverture dans un nouvel onglet"
        >
          <img
            src="/tmdb-logo.svg"
            alt="The Movie Database (TMDB)"
            class="h-auto w-40 sm:w-52"
          >
        </a>
        <div
          class="relative flex min-h-40 flex-col justify-between overflow-hidden bg-ink p-5 text-white sm:min-h-48 sm:p-8 lg:p-10"
        >
          <span
            class="absolute -top-8 -right-8 aspect-square w-32 rotate-12 border-2 border-ink bg-highlight"
            aria-hidden="true"
          />
          <div class="relative z-10 mt-2 sm:mt-5">
            <h2
              id="tmdb-heading"
              class="text-2xl font-black uppercase tracking-[-0.03em] sm:text-3xl"
            >
              The Movie Database
            </h2>
            <p class="mt-4 max-w-2xl font-mono text-xs leading-6 text-white">
              This product uses the TMDB API but is not endorsed or certified by
              TMDB.
            </p>
          </div>
        </div>
      </section>

      <section
        v-for="section in creditSections"
        :key="section.id"
        class="mt-10 sm:mt-20"
        :aria-labelledby="`${section.id}-heading`"
      >
        <header
          class="mb-5 flex items-end justify-between gap-5 border-b-2 border-ink pb-4"
        >
          <h2
            :id="`${section.id}-heading`"
            class="text-2xl font-black uppercase tracking-[-0.03em] text-ink sm:text-4xl"
          >
            {{ section.title }}
          </h2>
        </header>

        <div
          class="provider-grid grid border-l-2 border-t-2 border-ink sm:grid-cols-2"
          :class="section.id === 'technologies' ? 'xl:grid-cols-6' : 'xl:grid-cols-4'"
        >
          <section
            v-for="credit in section.credits"
            :key="credit.brand"
            class="row-span-3 grid min-w-0 grid-rows-subgrid border-r-2 border-b-2 border-ink bg-surface [&:nth-child(3n+1)_.provider-link]:shadow-[inset_0_-4px_0_var(--color-highlight)] [&:nth-child(3n+2)_.provider-link]:shadow-[inset_0_-4px_0_#ffcf3f] [&:nth-child(3n)_.provider-link]:shadow-[inset_0_-4px_0_var(--color-accent)]"
            :aria-labelledby="`credit-${credit.brand.replaceAll(' ', '-')}`"
          >
            <div
              class="flex items-center justify-between border-b-2 border-ink bg-[#f1efe8] px-4 py-3"
            >
              <h3
                :id="`credit-${credit.brand.replaceAll(' ', '-')}`"
                class="font-mono text-[0.65rem] font-black uppercase tracking-[0.12em] text-ink"
              >
                {{ credit.name }}
              </h3>
            </div>
            <a
              :href="credit.url"
              class="provider-link flex min-h-32 items-center justify-center px-4 py-6 hover:bg-[#f1efe8] focus-visible:z-10 focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent focus-visible:ring-inset sm:min-h-40 sm:px-6 sm:py-8"
              target="_blank"
              rel="noopener noreferrer"
              :aria-label="`Site officiel ${credit.name}, ouverture dans un nouvel onglet`"
            >
              <span
                class="provider-logo flex h-16 w-full items-center justify-center"
              >
                <BrandLogo :brand="credit.brand" variant="display" decorative />
              </span>
            </a>
            <p
              class="border-t-2 border-ink px-4 py-4 text-xs leading-5 text-ink sm:py-5"
            >
              La marque et le logo {{ credit.trademark ?? credit.name }}
              appartiennent à leurs propriétaires respectifs. Leur présence
              n’implique ni affiliation avec MesSeances, ni approbation de
              MesSeances.
            </p>
          </section>
        </div>
      </section>

      <section class="mt-10 sm:mt-20" aria-labelledby="cartography-heading">
        <header
          class="mb-5 flex items-end justify-between gap-5 border-b-2 border-ink pb-4"
        >
          <h2
            id="cartography-heading"
            class="text-2xl font-black uppercase tracking-[-0.03em] text-ink sm:text-4xl"
          >
            Cartographie
          </h2>
        </header>

        <div
          class="grid border-l-2 border-t-2 border-ink sm:grid-cols-2 xl:grid-cols-3"
        >
          <a
            v-for="credit in cartographyCredits"
            :key="credit.name"
            :href="credit.url"
            class="flex min-h-32 min-w-0 flex-col border-r-2 border-b-2 border-ink bg-surface p-4 hover:bg-[#f1efe8] focus-visible:z-10 focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent focus-visible:ring-inset [&:nth-child(3n+1)]:shadow-[inset_0_-4px_0_var(--color-highlight)] [&:nth-child(3n+2)]:shadow-[inset_0_-4px_0_#ffcf3f] [&:nth-child(3n)]:shadow-[inset_0_-4px_0_var(--color-accent)] sm:min-h-40 sm:last:col-span-2 sm:p-6 xl:last:col-span-1"
            target="_blank"
            rel="noopener noreferrer"
          >
            <span
              class="font-mono text-[0.65rem] font-black uppercase tracking-[0.12em] text-ink"
              >Attribution</span
            >
            <span
              class="mt-6 text-xl font-black uppercase leading-tight tracking-[-0.03em] text-ink sm:mt-8 sm:text-2xl"
              >{{
                credit.name
              }}</span
            >
            <span class="mt-auto pt-4 text-xs leading-5 text-ink sm:pt-6"
              >{{ credit.role
              }}<span class="sr-only"
                >, ouverture dans un nouvel onglet</span
              ></span
            >
          </a>
        </div>
      </section>
    </div>
  </StaticPageLayout>
</template>

<style scoped>
.provider-logo :deep(img) {
  width: auto !important;
  max-width: min(100%, 13rem) !important;
  height: 4rem !important;
  object-fit: contain;
}
</style>
