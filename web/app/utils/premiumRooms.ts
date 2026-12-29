import type { PremiumRooms, SessionLabel } from '~/types/api'

export const PREMIUM_LABEL = 'Premium'

type Labels = readonly SessionLabel[] | null | undefined

export function isPremiumRoom(labels: Labels): boolean {
  return labels?.includes('premium_room') === true
}

function withPremium(room: string, labels: Labels): string {
  return isPremiumRoom(labels) ? `${room} · ${PREMIUM_LABEL}` : room
}

/** The room as its cinema names it: « 5 · Premium ». */
export function roomName(room: string, labels: Labels): string {
  return withPremium(room, labels)
}

/** The room of a session card: « Salle 5 · Premium ». */
export function roomLabel(room: string, labels: Labels): string {
  const name = room.trim().replace(/^salle\b\s*/i, '')
  return withPremium(name ? `Salle ${name}` : 'Salle', labels)
}

/** « Cinéma Premium », or how many of its rooms are: « 3 salles Premium ». */
export function premiumCinemaLabel(
  premium: PremiumRooms | null | undefined,
): string {
  if (!premium) return ''
  if (premium.whole_cinema) return `Cinéma ${PREMIUM_LABEL}`
  return `${premium.rooms} salle${premium.rooms === 1 ? '' : 's'} ${PREMIUM_LABEL}`
}
