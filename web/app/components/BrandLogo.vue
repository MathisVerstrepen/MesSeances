<script setup lang="ts">
import cgrLogoLarge from '~/assets/imgs/cgr_logo_large.webp?no-inline'
import cgrLogoSmall from '~/assets/imgs/cgr_logo_small.webp?no-inline'
import cinevilleLogoLarge from '~/assets/imgs/cineville_logo_large.webp?no-inline'
import cinevilleLogoSmall from '~/assets/imgs/cineville_logo_small.webp?no-inline'
import cinewestLogo from '~/assets/imgs/cinewest_logo.svg?no-inline'
import mk2Logo from '~/assets/imgs/mk2_logo.svg?no-inline'
import grandEcranLogoSmall from '~/assets/imgs/grand_ecran_logo_small.webp?no-inline'
import noeCinemasLogoSmall from '~/assets/imgs/noe_cinema_logo_small.webp?no-inline'
import veoLogo from '~/assets/brands/veocinema_logo.svg?no-inline'
import majesticLogo from '~/assets/brands/majestic_logo.svg?no-inline'
import cineodeLogo from '~/assets/brands/cineode_logo.svg?no-inline'
import cinemovidaLogo from '~/assets/brands/cinemovida_logo.svg?no-inline'
import ocineLogo from '~/assets/brands/ocine_logo.svg?no-inline'
import confluencesLogo from '~/assets/brands/confluences_logo.svg?no-inline'
import cineplanetLogo from '~/assets/brands/cineplanet_logo.svg?no-inline'
import cineparadisLogo from '~/assets/brands/cineparadis_logo.svg?no-inline'
import dulacLogo from '~/assets/brands/dulac_logo.svg?no-inline'
import grandclubLogo from '~/assets/brands/grandclub_logo.svg?no-inline'
import utopiaLogoLarge from '~/assets/imgs/utopia_logo_large.webp?no-inline'
import utopiaLogoSmall from '~/assets/brands/utopia_logo_small.svg?no-inline'
import artEtEssaiLogo from '~/assets/brands/art_et_essai_logo.svg?no-inline'
import artEtEssaiLogoWhite from '~/assets/brands/art_et_essai_logo_white.svg?no-inline'
import artEtEssaiLogoSmall from '~/assets/brands/art_et_essai_logo_small.svg?no-inline'
import artEtEssaiLogoSmallWhite from '~/assets/brands/art_et_essai_logo_small_white.svg?no-inline'
import cinemaLogo from '~/assets/brands/cinema_logo.svg?no-inline'
import megaramaLogoSmall from '~/assets/imgs/megarama_logo_small.webp?no-inline'
import imaxLogoLarge from '~/assets/imgs/imax_logo_large.webp?no-inline'
import imaxLogoSmall from '~/assets/imgs/imax_logo_small.webp?no-inline'
import iceLogoLarge from '~/assets/imgs/ice_logo_large.webp?no-inline'
import iceLogoSmall from '~/assets/imgs/ice_logo_small.webp?no-inline'
import infinityVisionLogoLarge from '~/assets/imgs/infinity_vision_logo_large.png?no-inline'
import infinityVisionLogoSmall from '~/assets/imgs/infinity_vision_logo_small.png?no-inline'
import kinepolisLogoLarge from '~/assets/imgs/kinepolis_logo_large.webp?no-inline'
import kinepolisLogoSmall from '~/assets/imgs/kinepolis_logo_small.webp?no-inline'
import logo4DXLarge from '~/assets/imgs/logo_4DX_large.webp?no-inline'
import logo4DXSmall from '~/assets/imgs/logo_4DX_small.webp?no-inline'
import laserUltraLogoLarge from '~/assets/imgs/logo_laser_ultra_large.webp?no-inline'
import laserUltraLogoSmall from '~/assets/imgs/logo_laser_ultra_small.webp?no-inline'
import logoDolbyLarge from '~/assets/imgs/logo_dolby_large.webp?no-inline'
import logoDolbySmall from '~/assets/imgs/logo_dolby_small.webp?no-inline'
import patheLogoLarge from '~/assets/imgs/pathe_logo_large.webp?no-inline'
import patheLogoSmall from '~/assets/imgs/pathe_logo_small.webp?no-inline'
import screenXLogoLarge from '~/assets/imgs/logo_screenx_large.webp?no-inline'
import screenXLogoSmall from '~/assets/imgs/logo_screenx_small.webp?no-inline'
import scareLogo from '~/assets/imgs/scare_logo.webp?no-inline'
import ticketingcineLogo from '~/assets/imgs/ticketingcine_logo.webp?no-inline'
import ugcLogo from '~/assets/imgs/ugc_logo.svg?no-inline'

type Brand =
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
  | 'Art et Essai'
  | 'Cinéma'
  | 'TicketingCiné'
  | 'SCARE'
  | 'IMAX'
  | 'KINEPOLIS'
  | 'PATHE'
  | '3D'
  | 'DOLBY'
  | 'SCREENX'
  | 'LASER_ULTRA'
  | '4DX'
  | 'ICE'
  | 'INFINITY_VISION'

const props = withDefaults(
  defineProps<{
    brand: Brand
    variant?: 'inline' | 'display'
    decorative?: boolean
    // On a dark image: white, unless the logo has its own background.
    white?: boolean
  }>(),
  {
    variant: 'inline',
    decorative: false,
    white: false,
  },
)

const sources = {
  UGC: { inline: ugcLogo, display: ugcLogo },
  CGR: { inline: cgrLogoSmall, display: cgrLogoLarge },
  MEGARAMA: { inline: megaramaLogoSmall, display: megaramaLogoSmall },
  CINEVILLE: { inline: cinevilleLogoSmall, display: cinevilleLogoLarge },
  MK2: { inline: mk2Logo, display: mk2Logo },
  CINEWEST: { inline: cinewestLogo, display: cinewestLogo },
  'Grand Ecran': { inline: grandEcranLogoSmall, display: grandEcranLogoSmall },
  'Noé Cinémas': { inline: noeCinemasLogoSmall, display: noeCinemasLogoSmall },
  'Véo Cinémas': { inline: veoLogo, display: veoLogo },
  'Majestic Cinémas': { inline: majesticLogo, display: majesticLogo },
  Cinéode: { inline: cineodeLogo, display: cineodeLogo },
  'Ciné-Movida': { inline: cinemovidaLogo, display: cinemovidaLogo },
  Ociné: { inline: ocineLogo, display: ocineLogo },
  Utopia: { inline: utopiaLogoSmall, display: utopiaLogoLarge },
  Confluences: { inline: confluencesLogo, display: confluencesLogo },
  Cineplanet: { inline: cineplanetLogo, display: cineplanetLogo },
  Cinéparadis: { inline: cineparadisLogo, display: cineparadisLogo },
  'Dulac Cinémas': { inline: dulacLogo, display: dulacLogo },
  'Le Grand Club': { inline: grandclubLogo, display: grandclubLogo },
  'Art et Essai': { inline: artEtEssaiLogoSmall, display: artEtEssaiLogo },
  Cinéma: { inline: cinemaLogo, display: cinemaLogo },
  TicketingCiné: { inline: ticketingcineLogo, display: ticketingcineLogo },
  SCARE: { inline: scareLogo, display: scareLogo },
  IMAX: { inline: imaxLogoSmall, display: imaxLogoLarge },
  KINEPOLIS: { inline: kinepolisLogoSmall, display: kinepolisLogoLarge },
  PATHE: { inline: patheLogoSmall, display: patheLogoLarge },
  DOLBY: { inline: logoDolbySmall, display: logoDolbyLarge },
  SCREENX: { inline: screenXLogoSmall, display: screenXLogoLarge },
  LASER_ULTRA: { inline: laserUltraLogoSmall, display: laserUltraLogoLarge },
  '4DX': { inline: logo4DXSmall, display: logo4DXLarge },
  ICE: { inline: iceLogoSmall, display: iceLogoLarge },
  INFINITY_VISION: {
    inline: infinityVisionLogoSmall,
    display: infinityVisionLogoLarge,
  },
} satisfies Record<Exclude<Brand, '3D'>, Record<'inline' | 'display', string>>

// Natural file sizes. Without them the browser lays out a zero-width logo until
// the image is decoded, then wraps the line and moves the page under the reader.
const dimensions = {
  UGC: { inline: [1500, 1007], display: [1500, 1007] },
  CGR: { inline: [300, 266], display: [1500, 1332] },
  MEGARAMA: { inline: [300, 300], display: [300, 300] },
  CINEVILLE: { inline: [300, 300], display: [800, 800] },
  MK2: { inline: [1000, 425], display: [1000, 425] },
  CINEWEST: { inline: [300, 300], display: [300, 300] },
  'Grand Ecran': { inline: [300, 154], display: [300, 154] },
  'Noé Cinémas': { inline: [300, 146], display: [300, 146] },
  'Véo Cinémas': { inline: [2357, 1485], display: [2357, 1485] },
  'Majestic Cinémas': { inline: [160, 160], display: [160, 160] },
  Cinéode: { inline: [310, 139], display: [310, 139] },
  'Ciné-Movida': { inline: [480, 480], display: [480, 480] },
  Ociné: { inline: [369, 261], display: [369, 261] },
  Utopia: { inline: [400, 181], display: [391, 137] },
  Confluences: { inline: [400, 175], display: [400, 175] },
  Cineplanet: { inline: [398, 400], display: [398, 400] },
  Cinéparadis: { inline: [400, 228], display: [400, 228] },
  'Dulac Cinémas': { inline: [400, 124], display: [400, 124] },
  'Le Grand Club': { inline: [400, 241], display: [400, 241] },
  'Art et Essai': { inline: [58, 40], display: [187, 40] },
  Cinéma: { inline: [40, 40], display: [40, 40] },
  TicketingCiné: { inline: [640, 212], display: [640, 212] },
  SCARE: { inline: [600, 300], display: [600, 300] },
  IMAX: { inline: [300, 57], display: [3840, 728] },
  KINEPOLIS: { inline: [300, 302], display: [1488, 1498] },
  PATHE: { inline: [300, 224], display: [1280, 956] },
  DOLBY: { inline: [300, 76], display: [1500, 380] },
  SCREENX: { inline: [300, 64], display: [1500, 319] },
  LASER_ULTRA: { inline: [300, 26], display: [1081, 95] },
  '4DX': { inline: [300, 121], display: [960, 386] },
  ICE: { inline: [300, 318], display: [680, 721] },
  INFINITY_VISION: { inline: [300, 61], display: [1129, 228] },
} satisfies Record<
  Exclude<Brand, '3D'>,
  Record<'inline' | 'display', [width: number, height: number]>
>

// Logos drawn on a filled shape: whitened, they would be a blank shape. Their
// own colors stay readable on any image.
const filledBrands: ReadonlySet<Brand> = new Set([
  'CGR',
  'MEGARAMA',
  'CINEVILLE',
  'Grand Ecran',
  'Noé Cinémas',
  'Véo Cinémas',
  'Majestic Cinémas',
  'Ociné',
  'Utopia',
  'Confluences',
  'Cineplanet',
  'Le Grand Club',
  'SCARE',
  'KINEPOLIS',
  'PATHE',
])
// Logos whose white version keeps a color have their own file.
const whiteSources: ReadonlyMap<
  Brand,
  Record<'inline' | 'display', string>
> = new Map([
  [
    'Art et Essai',
    { inline: artEtEssaiLogoSmallWhite, display: artEtEssaiLogoWhite },
  ],
])
const whitened = computed(
  () =>
    props.white &&
    !filledBrands.has(props.brand) &&
    !whiteSources.has(props.brand),
)

const source = computed(() =>
  props.brand === '3D'
    ? ''
    : (props.white && whiteSources.get(props.brand)?.[props.variant]) ||
      sources[props.brand][props.variant],
)
const dimension = computed(() =>
  props.brand === '3D' ? undefined : dimensions[props.brand][props.variant],
)
const accessibleNames = {
  UGC: 'UGC',
  CGR: 'CGR Cinémas',
  MEGARAMA: 'Megarama',
  CINEVILLE: 'Cinéville',
  MK2: 'MK2',
  CINEWEST: 'Cinewest',
  'Grand Ecran': 'Grand Ecran',
  'Noé Cinémas': 'Noé Cinémas',
  'Véo Cinémas': 'Véo Cinémas',
  'Majestic Cinémas': 'Majestic Cinémas',
  Cinéode: 'Cinéode',
  'Ciné-Movida': 'Ciné-Movida',
  Ociné: 'Ociné',
  Utopia: 'Utopia',
  Confluences: 'Cinéma Confluences',
  Cineplanet: 'Cineplanet',
  Cinéparadis: 'Cinéparadis',
  'Dulac Cinémas': 'Dulac Cinémas',
  'Le Grand Club': 'Le Grand Club',
  'Art et Essai': 'Cinéma classé Art et Essai',
  Cinéma: 'Cinéma',
  TicketingCiné: 'TicketingCiné',
  SCARE: 'SCARE',
  IMAX: 'IMAX',
  KINEPOLIS: 'Kinepolis',
  PATHE: 'Pathé',
  '3D': '3D',
  DOLBY: 'Dolby',
  SCREENX: 'ScreenX',
  LASER_ULTRA: 'Laser ULTRA by Kinepolis',
  '4DX': '4DX',
  ICE: 'ICE',
  INFINITY_VISION: 'Infinity Vision',
} satisfies Record<Brand, string>

// Brands of cinemas read through a ticketing platform, and the platforms
// themselves: two-line or detailed logos, taller than the text to stay readable.
const cinemaBrandSizes: ReadonlyMap<
  Brand,
  Record<'inline' | 'display', string>
> = new Map([
  [
    'Utopia',
    { inline: 'h-[1.6em] w-auto align-middle', display: 'w-44 sm:w-52' },
  ],
  [
    'Confluences',
    { inline: 'h-[1.6em] w-auto align-middle', display: 'w-36 sm:w-40' },
  ],
  [
    'Cineplanet',
    {
      inline: 'h-[2em] w-[2em] align-middle',
      display: 'aspect-square w-20 sm:w-24',
    },
  ],
  [
    'Cinéparadis',
    { inline: 'h-[1.6em] w-auto align-middle', display: 'w-28 sm:w-32' },
  ],
  [
    'Dulac Cinémas',
    { inline: 'h-[1.4em] w-auto align-middle', display: 'w-36 sm:w-40' },
  ],
  [
    'Le Grand Club',
    { inline: 'h-[1.6em] w-auto align-middle', display: 'w-28 sm:w-32' },
  ],
  [
    'TicketingCiné',
    { inline: 'h-[1.6em] w-auto align-middle', display: 'w-40 sm:w-48' },
  ],
  [
    'SCARE',
    {
      inline: 'h-[1.6em] w-auto align-middle',
      // The file has a white background: blend it into the card's hover color.
      display: 'w-28 mix-blend-multiply sm:w-32',
    },
  ],
])
const cinemaBrandSize = computed(
  () => cinemaBrandSizes.get(props.brand)?.[props.variant],
)
</script>

<template>
  <span v-if="brand === '3D'" :aria-hidden="decorative ? 'true' : undefined"
    >3D</span
  >
  <img
    v-else
    :src="source"
    :width="dimension?.[0]"
    :height="dimension?.[1]"
    :alt="decorative ? '' : accessibleNames[brand]"
    :aria-hidden="decorative ? 'true' : undefined"
    class="inline-block max-w-full shrink-0 select-none object-contain"
    :class="[whitened ? 'brightness-0 invert' : '', brand === 'Grand Ecran' ? 'bg-ink' : brand === 'Noé Cinémas' ? 'bg-white' : '', cinemaBrandSize
      ? cinemaBrandSize
      : brand === 'Ociné'
      ? (variant === 'display' ? 'w-24 sm:w-28' : 'h-[1.6em] w-auto align-middle')
      : brand === 'Art et Essai'
      ? (variant === 'display' ? 'w-36 sm:w-40' : 'h-[1.6em] w-auto align-middle')
      : brand === 'Cinéma'
      ? (variant === 'display' ? 'aspect-square w-12 sm:w-14' : 'h-[1.15em] w-auto align-[-0.18em]')
      : brand === 'Ciné-Movida'
      ? (variant === 'display' ? 'aspect-square w-20 sm:w-24' : 'h-[2em] w-[2em] align-middle')
      : brand === 'ICE'
      ? (variant === 'display' ? 'h-16 w-auto sm:h-20' : 'h-[2em] w-auto align-middle')
      : variant === 'display'
      ? (brand === 'UGC' || brand === 'MEGARAMA' || brand === 'CINEVILLE' || brand === 'MK2' || brand === 'CINEWEST' || brand === 'Grand Ecran' || brand === 'Noé Cinémas' || brand === 'Véo Cinémas' || brand === 'Majestic Cinémas' || brand === 'Cinéode' ? 'w-36 sm:w-40' : brand === 'CGR' || brand === 'KINEPOLIS' || brand === 'PATHE' ? 'w-44 sm:w-48' : 'w-44 sm:w-52')
      : (brand === 'UGC' || brand === 'MEGARAMA' || brand === 'CINEVILLE' || brand === 'MK2' || brand === 'CINEWEST' || brand === 'Grand Ecran' || brand === 'Noé Cinémas' || brand === 'Véo Cinémas' || brand === 'Majestic Cinémas' || brand === 'Cinéode' ? 'h-[1.15em] w-auto align-[-0.18em]' : brand === 'CGR' || brand === 'KINEPOLIS' || brand === 'PATHE' ? 'h-[0.9em] w-auto align-[-0.12em]' : 'h-[0.68em] w-auto align-[-0.06em]')]"
  >
</template>
