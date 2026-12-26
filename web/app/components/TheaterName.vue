<script setup lang="ts">
import { computed } from 'vue'
import type { CinemaBrand, CinemaChain, Provider } from '~/types/api'
import { isArtEtEssai } from '~/utils/artEtEssai'
import { isCinemaBrand } from '~/utils/cinemaBrands'
import { publicChain } from '~/utils/cinemaChains'

const props = defineProps<{
  name: string
  provider: Provider
  // Names the brand of a cinema read through a ticketing platform.
  theaterId?: string
  // The chain itself, where the name is a chain and not one cinema.
  chain?: CinemaChain
  variant?: 'inline' | 'hero'
  // Size of the hero logo for a preview narrower or wider than the window.
  heroSize?: 'narrow' | 'wide'
  decorative?: boolean
  logoClass?: string
  // Styles the name alone: an underline set around both would also run under
  // the space after the logo.
  nameClass?: string
  // The name sits on a dark image.
  whiteLogo?: boolean
  // The logo opens the film on the cinema's own source, the name the cinema
  // page: either can be missing, such as on that cinema's own page.
  cinemaUrl?: string
  movieUrl?: string | null
  movieTitle?: string
  // Text-height links for dense lists, such as the account activity timeline.
  compact?: boolean
}>()

const providerBrands = {
  ugc: 'UGC',
  cgr: 'CGR',
  kinepolis: 'KINEPOLIS',
  pathe: 'PATHE',
  megarama: 'MEGARAMA',
  cineville: 'CINEVILLE',
  mk2: 'MK2',
  cinewest: 'CINEWEST',
  grandecran: 'Grand Ecran',
  noecinemas: 'Noé Cinémas',
  veo: 'Véo Cinémas',
  majestic: 'Majestic Cinémas',
  cineode: 'Cinéode',
  cinemovida: 'Ciné-Movida',
  ocine: 'Ociné',
  ticketingcine: 'Cinéma',
  scare: 'Cinéma',
  webedia: 'Cinéma',
  cotecine: 'Cinéma',
  cinedigital: 'Cinéma',
  notrebilletterie: 'Cinéma',
  cinemasites: 'Cinéma',
  arinasoft: 'Cinéma',
} as const satisfies Record<Provider, string>

const cinemaBrandLogos = {
  utopia: 'Utopia',
  confluences: 'Confluences',
  cineplanet: 'Cineplanet',
  cineparadis: 'Cinéparadis',
  dulac: 'Dulac Cinémas',
  grandclub: 'Le Grand Club',
} as const satisfies Record<CinemaBrand, string>

const cinemaBrand = computed(() => {
  const chain = props.chain ?? publicChain(props.provider, props.theaterId)
  return isCinemaBrand(chain) ? chain : null
})
const logoBrand = computed(() => {
  if (cinemaBrand.value) return cinemaBrandLogos[cinemaBrand.value]
  if (!props.chain && props.theaterId && isArtEtEssai(props.theaterId))
    return 'Art et Essai'
  return providerBrands[props.provider]
})

// Framed logo of the cinema page: most logos are wide, a few are not.
const heroFrameSize = computed(() => {
  if (logoBrand.value === 'Art et Essai') return 'h-[52px] w-44 lg:h-14 lg:w-52'
  if (logoBrand.value === 'Cinéma') return 'h-16 w-16 lg:h-20 lg:w-20'
  switch (cinemaBrand.value ?? props.provider) {
    case 'cinemovida':
    case 'cineplanet':
      return 'h-20 w-20 lg:h-24 lg:w-24'
    case 'ocine':
    case 'cineparadis':
    case 'grandclub':
      return 'h-20 w-28 lg:h-24 lg:w-32'
    case 'utopia':
    case 'confluences':
      return 'h-20 w-44 lg:h-24 lg:w-52'
    default:
      return null
  }
})

// A preview applies one side of the « lg: » breakpoint. Tailwind only generates
// the classes it reads: h-9 h-14 h-20 h-24 w-20 w-24 w-32 w-36 w-52.
function heroClasses(classes: string): string {
  if (!props.heroSize) return classes
  const [wide, narrow] = [true, false].map((large) =>
    classes.split(' ').filter((name) => name.startsWith('lg:') === large),
  )
  return props.heroSize === 'narrow'
    ? narrow!.join(' ')
    : wide!.map((name) => name.slice('lg:'.length)).join(' ')
}

// Independent cinemas are named by their data source, not a chain brand.
const sourceName = computed(() => {
  switch (props.provider) {
    case 'ticketingcine':
      return 'TicketingCiné'
    case 'scare':
      return 'SCARE'
    case 'webedia':
    case 'cotecine':
    case 'cinedigital':
    case 'notrebilletterie':
    case 'cinemasites':
    case 'arinasoft':
      return 'le site du cinéma'
    default:
      return providerBrands[props.provider]
  }
})

// Normalize only for accessible-name detection, never for visible source text.
// Accent folding also covers multi-word Grand Écran, including decomposed accents.
const nameIncludesProvider = computed(() => {
  // The neutral reel says nothing the name does not.
  if (logoBrand.value === 'Cinéma') return true
  const name = props.name.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
  if (cinemaBrand.value)
    return cinemaBrand.value === 'grandclub'
      ? /(?<![\p{L}\p{N}_])grand\s+club(?![\p{L}\p{N}_])/u.test(name)
      : name.split(/[^\p{L}\p{N}_]+/u).includes(cinemaBrand.value)
  return (
    name.split(/[^\p{L}\p{N}_]+/u).includes(props.provider) ||
    (props.provider === 'grandecran' &&
      /(?<![\p{L}\p{N}_])grand\s+ecran(?![\p{L}\p{N}_])/u.test(name)) ||
    (props.provider === 'noecinemas' &&
      /(?<![\p{L}\p{N}_])noe\s+cinemas(?![\p{L}\p{N}_])/u.test(name)) ||
    (props.provider === 'cinemovida' &&
      /(?<![\p{L}\p{N}_])cine[-\s]?movida(?![\p{L}\p{N}_])/u.test(name))
  )
})
</script>

<template>
  <span
    v-if="variant === 'hero'"
    class="block"
    :aria-hidden="decorative ? 'true' : undefined"
  >
    <span
      class="mb-4 flex max-w-full items-center justify-center border-2 border-ink bg-white p-2"
      :class="heroClasses(heroFrameSize ?? 'h-[52px] w-[130px] lg:h-14 lg:w-36')"
    >
      <BrandLogo
        :brand="logoBrand"
        :white="whiteLogo"
        variant="display"
        :decorative="decorative || nameIncludesProvider"
        class="max-w-full object-contain"
        :class="[heroFrameSize ? 'h-full w-full' : heroClasses('h-8 lg:h-9'), logoClass]"
      />
    </span>
    <span class="block break-words [overflow-wrap:anywhere]">{{ name }}</span>
  </span>
  <span
    v-else-if="cinemaUrl || movieUrl"
    class="max-w-full"
    :class="compact ? 'flex w-fit items-start gap-1' : 'inline-flex items-center gap-1.5'"
    ><a
      v-if="movieUrl"
      :href="movieUrl"
      target="_blank"
      rel="noopener noreferrer"
      :aria-label="`Voir ${movieTitle || 'la fiche du film'} sur ${sourceName}`"
      class="shrink-0 rounded-sm hover:opacity-75"
      :class="compact ? 'focus-visible:outline-solid focus-visible:outline-3 focus-visible:outline-offset-4 focus-visible:outline-ink' : 'inline-flex min-h-11 items-center focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary'"
      ><BrandLogo
        :brand="logoBrand"
        :white="whiteLogo"
        decorative
        :class="logoClass"
      /></a
    ><span v-else-if="compact" class="shrink-0"
      ><BrandLogo
        :brand="logoBrand"
        :white="whiteLogo"
        :decorative="decorative || nameIncludesProvider"
        :class="logoClass"
      /></span
    ><BrandLogo
      v-else
      :brand="logoBrand"
      :white="whiteLogo"
      :decorative="decorative || nameIncludesProvider"
      :class="logoClass"
    />
    <NuxtLink
      v-if="cinemaUrl"
      :to="cinemaUrl"
      class="min-w-0 underline underline-offset-4 hover:text-primary"
      :class="compact ? 'break-words [overflow-wrap:anywhere] focus-visible:outline-solid focus-visible:outline-3 focus-visible:outline-offset-4 focus-visible:outline-ink' : 'inline-flex min-h-11 items-center decoration-2'"
      >{{
        name
      }}</NuxtLink
    ><span
      v-else
      class="min-w-0"
      :class="compact ? 'break-words [overflow-wrap:anywhere]' : 'inline-flex items-center'"
      >{{
        name
      }}</span
    ></span
  >
  <span v-else-if="nameClass" :aria-hidden="decorative ? 'true' : undefined"
    ><BrandLogo
      :brand="logoBrand"
      :white="whiteLogo"
      :decorative="decorative || nameIncludesProvider"
      :class="logoClass"
    />{{ ' ' }}<span :class="nameClass">{{ name }}</span></span
  >
  <span v-else :aria-hidden="decorative ? 'true' : undefined"
    ><BrandLogo
      :brand="logoBrand"
      :white="whiteLogo"
      :decorative="decorative || nameIncludesProvider"
      :class="logoClass"
    /> {{ name }}</span
  >
</template>
