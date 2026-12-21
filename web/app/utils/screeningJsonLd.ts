import type { Showtime } from '../types/api.ts'
import { safeBookingUrl } from './bookingUrl.ts'
import { formatLabel } from './formats.ts'
import type { JsonLdNode, JsonLdPostalAddress } from './jsonLd.ts'
import { hasCanonicalShowtimeEnd } from './showtimeEnd.ts'

export interface ScreeningEventContext {
  theaterId: string
  theaterName: string
  originalLanguage: string | null | undefined
  image?: string | null
}

export interface SessionEventContext extends ScreeningEventContext {
  /** `@id` of the cinema's node. */
  theaterNodeId: string
  /** Page of the film, activity, talk or on-site show. */
  movieUrl: string
  description?: string
}

type EventDetails = Pick<
  JsonLdNode,
  'name' | 'eventStatus' | 'eventAttendanceMode' | 'offers' | 'image'
>

type ScreeningEventDetails = Pick<
  JsonLdNode,
  | 'name'
  | 'eventStatus'
  | 'eventAttendanceMode'
  | 'inLanguage'
  | 'subtitleLanguage'
  | 'videoFormat'
  | 'offers'
  | 'image'
>

const LANGUAGE_CODE = /^[a-z]{2,3}$/

// Screening language codes describe audio and subtitles separately.
function screeningLanguages(
  language: Showtime['language'],
  originalLanguage: string | null | undefined,
): Pick<JsonLdNode, 'inLanguage' | 'subtitleLanguage'> {
  const original = originalLanguage?.trim().toLowerCase() ?? ''
  const originalAudio = LANGUAGE_CODE.test(original) ? original : undefined
  switch (language) {
    case 'VF':
      return { inLanguage: 'fr' }
    case 'VF_SME':
    case 'VFSTF':
      return { inLanguage: 'fr', subtitleLanguage: 'fr' }
    case 'VOSTFR':
      return originalAudio
        ? { inLanguage: originalAudio, subtitleLanguage: 'fr' }
        : { subtitleLanguage: 'fr' }
    case 'VO':
      return originalAudio ? { inLanguage: originalAudio } : {}
    default:
      return {}
  }
}

function eventDetails(
  showtime: Showtime,
  context: ScreeningEventContext,
): EventDetails {
  const details: EventDetails = {
    name: `${showtime.movie.title.trim()} à ${context.theaterName.trim()}`,
    eventStatus: 'https://schema.org/EventScheduled',
    eventAttendanceMode: 'https://schema.org/OfflineEventAttendanceMode',
  }
  const booking = safeBookingUrl(
    showtime.booking_url,
    showtime.provider,
    showtime.id,
    context.theaterId,
  )
  // Generic cinema websites are not offers for this screening.
  if (booking?.kind === 'booking')
    details.offers = { '@type': 'Offer', url: booking.url }
  if (context.image) details.image = context.image
  return details
}

export function screeningEventDetails(
  showtime: Showtime,
  context: ScreeningEventContext,
): ScreeningEventDetails {
  const details: ScreeningEventDetails = {
    ...eventDetails(showtime, context),
    ...screeningLanguages(showtime.language, context.originalLanguage),
  }
  if (showtime.format) details.videoFormat = formatLabel(showtime.format)
  return details
}

/** Movie node a film's sessions present. */
export function movieNodeId(movieUrl: string): string {
  return `${movieUrl}#movie`
}

/**
 * A session: the screening of the page's film, or a plain event for an
 * activity, a talk or an on-site show, which have no Movie node.
 */
export function sessionEvent(
  showtime: Showtime,
  context: SessionEventContext,
): JsonLdNode {
  const event: JsonLdNode = showtime.movie.non_film
    ? {
        '@type': 'Event',
        ...eventDetails(showtime, context),
        url: context.movieUrl,
      }
    : {
        '@type': 'ScreeningEvent',
        ...screeningEventDetails(showtime, context),
        workPresented: { '@id': movieNodeId(context.movieUrl) },
      }
  if (showtime.movie.non_film && context.description)
    event.description = context.description
  event.startDate = showtime.start_time
  if (hasCanonicalShowtimeEnd(showtime.start_time, showtime.end_time))
    event.endDate = showtime.end_time
  event.location = { '@id': context.theaterNodeId }
  return event
}

export function theaterPostalAddress(theater: {
  address?: string | null
  postal_code?: string | null
  city?: string | null
}): JsonLdPostalAddress | undefined {
  const street = theater.address?.trim()
  const postalCode = theater.postal_code?.trim()
  const city = theater.city?.trim()
  if (!city) return undefined
  const address: JsonLdPostalAddress = {
    '@type': 'PostalAddress',
    addressLocality: city,
    addressCountry: 'FR',
  }
  if (street) address.streetAddress = street
  if (postalCode) address.postalCode = postalCode
  return address
}
