<script setup lang="ts">
import { inject, type VNode } from 'vue'
import type { Provider } from '~/types/api'
import { safeBookingUrl } from '~/utils/bookingUrl'
import type { ReservationTracker } from '~/utils/publicAnalytics'

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  url?: string | null
  provider?: Provider | null
  showtimeId?: string | null
  theaterId?: string | null
  /** Showtime start, only bucketed into a delay by public analytics. */
  startTime?: string | null
  ariaLabel?: string
  availableClass?: string
  unavailableClass?: string
  unstyled?: boolean
  /** Id of the showtime details panel a plain click opens instead. */
  detailsControls?: string | null
  detailsExpanded?: boolean
  /** Showtime description, without any action, for the details names. */
  detailsLabel?: string
}>()

const emit = defineEmits<{
  openDetails: [event: MouseEvent]
}>()

defineSlots<{
  default?: (props: {
    available: boolean
    kind: 'booking' | 'website' | null
    label: string
  }) => VNode[]
}>()

const reservation = computed(() => {
  const booking = safeBookingUrl(
    props.url,
    props.provider,
    props.showtimeId,
    props.theaterId,
  )
  if (!booking) return null

  const labels = {
    ugc: 'Réserver sur UGC.fr',
    kinepolis: 'Réserver sur Kinepolis.fr',
    pathe: 'Réserver sur Pathé.fr',
    cgr: 'Réserver sur CGR Cinémas',
    megarama: 'Réserver sur Megarama',
    cineville: 'Réserver sur Cinéville',
    mk2: 'Réserver sur MK2',
    cinewest: 'Réserver sur Cinewest',
    grandecran: 'Réserver sur Grand Ecran',
    noecinemas: 'Réserver sur Noé Cinémas',
    veo: 'Réserver sur Véo Cinémas',
    majestic: 'Réserver sur Majestic Cinémas',
    cineode: 'Site du cinéma Cinéode',
    cinemovida: 'Réserver sur Ciné-Movida',
    ocine: 'Réserver sur Ociné',
    ticketingcine: 'Réserver sur TicketingCiné',
    scare: 'Réserver sur le site du cinéma',
    webedia: 'Réserver sur le site du cinéma',
    cotecine: 'Réserver sur le site du cinéma',
    cinedigital: 'Réserver sur le site du cinéma',
    notrebilletterie: 'Réserver sur le site du cinéma',
    cinemasites: 'Réserver sur le site du cinéma',
    arinasoft: 'Réserver sur le site du cinéma',
  } satisfies Record<Provider, string>
  return {
    provider: booking.provider,
    url: booking.url,
    kind: booking.kind,
    label:
      booking.kind === 'website'
        ? booking.provider === 'cineode'
          ? 'Site du cinéma Cinéode'
          : booking.provider === 'majestic'
            ? 'Site du cinéma Majestic'
            : booking.provider === 'veo'
              ? 'Site du cinéma Véo'
              : booking.provider === 'cinewest'
                ? 'Site du cinéma Cinewest'
                : 'Site du cinéma Megarama'
        : labels[booking.provider],
  }
})

const DETAILS_ACTION = 'voir les détails de la séance'
const linkLabel = computed(() => {
  const value = reservation.value
  if (!value) return undefined
  if (!props.detailsControls)
    return `${value.kind === 'website' ? value.label : props.ariaLabel || value.label}, ouverture dans un nouvel onglet`
  // A website fallback never claims a reservation.
  if (value.kind === 'website')
    return `${props.detailsLabel ? `${props.detailsLabel}, ` : ''}${value.label}, ${DETAILS_ACTION}`
  return `${props.ariaLabel || value.label}, ${DETAILS_ACTION}`
})
const unavailableLabel = computed(() =>
  props.detailsLabel
    ? `${props.detailsLabel}, réservation indisponible, ${DETAILS_ACTION}`
    : undefined,
)

// Modified and middle clicks keep the native link: a new tab to the booking.
function openDetails(event: MouseEvent) {
  if (
    !props.detailsControls ||
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  )
    return
  event.preventDefault()
  emit('openDetails', event)
}

// Key RESERVATION_TRACKER_KEY of ~/utils/publicAnalytics, provided by the public
// analytics plugin only when Umami is configured; it drops private pages.
const trackReservation = inject<ReservationTracker | null>(
  'publicReservationAnalytics',
  null,
)

function trackOpening() {
  const value = reservation.value
  if (value)
    trackReservation?.({
      provider: value.provider,
      kind: value.kind,
      startTime: props.startTime ?? null,
    })
}

// Counted only when the native link opens: not when a plain click opens the
// details panel instead, nor when another handler cancelled it.
function onClick(event: MouseEvent) {
  openDetails(event)
  if (!event.defaultPrevented) trackOpening()
}

// A middle click opens a new tab without any click event.
function onAuxClick(event: MouseEvent) {
  if (event.button === 1 && !event.defaultPrevented) trackOpening()
}
</script>

<template>
  <a
    v-if="reservation"
    v-bind="$attrs"
    :href="reservation.url"
    target="_blank"
    rel="noopener noreferrer"
    :class="[unstyled ? '' : 'editorial-button', availableClass]"
    :aria-label="linkLabel"
    :aria-controls="detailsControls || undefined"
    :aria-expanded="detailsControls ? detailsExpanded === true : undefined"
    @click="onClick"
    @auxclick="onAuxClick"
  >
    <slot :available="true" :kind="reservation.kind" :label="reservation.label"
      ><BrandedText
        :text="reservation.label"
        decorative
        :white-logo="!unstyled"
      /></slot
    >
  </a>
  <button
    v-else-if="detailsControls"
    v-bind="$attrs"
    type="button"
    :class="['cursor-pointer', unstyled ? '' : 'inline-flex h-10 items-center text-sm font-medium text-muted', unavailableClass]"
    :aria-label="unavailableLabel"
    :aria-controls="detailsControls"
    :aria-expanded="detailsExpanded === true"
    @click="emit('openDetails', $event)"
  >
    <slot :available="false" :kind="null" label="Réservation indisponible"
      >Réservation indisponible</slot
    >
  </button>
  <span
    v-else
    v-bind="$attrs"
    :class="[unstyled ? '' : 'inline-flex h-10 items-center text-sm font-medium text-muted', unavailableClass]"
    aria-disabled="true"
  >
    <slot :available="false" :kind="null" label="Réservation indisponible"
      >Réservation indisponible</slot
    >
  </span>
</template>
