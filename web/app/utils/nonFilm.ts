import type {
  HideableSessionType,
  NonFilmKind,
  SessionType,
  SpecialScreening,
  TimelineResponse,
} from '~/types/api'

const nonFilmLabels = {
  game: 'Activité · Jeu',
  workshop: 'Activité · Atelier',
  animation: 'Activité · Animation',
  exhibition: 'Activité · Exposition',
  visit: 'Activité · Visite',
  meeting: 'Activité · Réunion',
  lecture: 'Conférence',
  encounter: 'Rencontre',
  show: 'Spectacle sur place',
  comedy: 'Spectacle sur place · Humour',
  hypnosis: 'Spectacle sur place · Hypnose',
} satisfies Record<NonFilmKind, string>

export const specialScreeningLabels = {
  film_lecture: 'Ciné-conférence',
  surprise: 'Film surprise',
} satisfies Record<SpecialScreening, string>

/** Only what sets a page apart from an ordinary film; null for a film. */
export function sessionType(movie: SessionType): SessionType | null {
  if (movie.non_film) return { non_film: movie.non_film }
  if (movie.special_screening)
    return { special_screening: movie.special_screening }
  return null
}

/** Badge of a page: « Activité · Jeu », « Ciné-conférence »; '' for a film. */
export function sessionTypeLabel(
  session: SessionType | null | undefined,
): string {
  if (session?.non_film) return nonFilmLabels[session.non_film.kind] ?? ''
  if (session?.special_screening)
    return specialScreeningLabels[session.special_screening] ?? ''
  return ''
}

/** Badge of a session held before the film's French release. */
export const ADVANCE_SCREENING_LABEL = 'Avant-première'

/** Badge of one session: the type of its page, else « Avant-première ». */
export function sessionLabel(
  type: SessionType | null | undefined,
  advanceScreening: boolean | undefined,
): string {
  return (
    sessionTypeLabel(type) || (advanceScreening ? ADVANCE_SCREENING_LABEL : '')
  )
}

/** Session types an account can hide or reduce, in display order. */
export const hideableSessionTypes: ReadonlyArray<{
  value: HideableSessionType
  label: string
  description: string
}> = [
  {
    value: 'activity',
    label: 'Activités',
    description:
      'Jeux, quiz, réalité virtuelle, ateliers, visites et autres activités proposées par les cinémas.',
  },
  {
    value: 'talk',
    label: 'Conférences',
    description: 'Conférences, masterclass et rencontres sans projection.',
  },
  {
    value: 'stage',
    label: 'Spectacles sur place',
    description:
      'Humour, hypnose et spectacles joués dans la salle. Les opéras, ballets et pièces retransmis restent affichés.',
  },
  {
    value: 'film_lecture',
    label: 'Ciné-conférences',
    description:
      'Films de voyage commentés sur scène, comme Connaissance du Monde.',
  },
  {
    value: 'surprise',
    label: 'Films surprise',
    description: 'Films dont le titre est dévoilé à la séance.',
  },
]

/**
 * Types reduced until an account chooses, and for visitors without one. The
 * API answers the same default to accounts (accounts/display_preferences.go).
 */
export const defaultReducedTypes: readonly HideableSessionType[] = ['activity']

export function isHideableSessionType(
  value: string,
): value is HideableSessionType {
  return hideableSessionTypes.some((type) => type.value === value)
}

/** Hideable types the film catalog and cinema activity list with films. */
export const catalogSessionTypes = [
  'film_lecture',
  'surprise',
] as const satisfies readonly SpecialScreening[]

/** The API's exclude_special_screenings parameter, '' to leave nothing out. */
export function excludedScreenings(
  hidden: ReadonlySet<HideableSessionType>,
): string {
  return catalogSessionTypes.filter((type) => hidden.has(type)).join(',')
}

/** Whether this session is of one of the hidden types. */
export function hiddenSession(
  session: SessionType | null | undefined,
  hidden: ReadonlySet<HideableSessionType>,
): boolean {
  const type = session?.non_film?.category ?? session?.special_screening
  return !!type && hidden.has(type)
}

/** A timeline without the sessions of the hidden types. */
export function withoutHiddenSessions(
  value: TimelineResponse,
  hidden: ReadonlySet<HideableSessionType>,
): TimelineResponse {
  if (hidden.size === 0) return value
  return {
    ...value,
    theaters: value.theaters
      .map((theater) => ({
        ...theater,
        showtimes: theater.showtimes.filter(
          (showtime) => !hiddenSession(showtime.movie, hidden),
        ),
      }))
      .filter((theater) => theater.showtimes.length > 0),
  }
}

/** Every class an administrator can give a page, as category:kind tokens. */
export const nonFilmTokenOptions: ReadonlyArray<{
  value: string
  label: string
}> = [
  { value: 'activity:game', label: 'Activité · Jeu' },
  { value: 'activity:workshop', label: 'Activité · Atelier' },
  { value: 'activity:animation', label: 'Activité · Animation' },
  { value: 'activity:exhibition', label: 'Activité · Exposition' },
  { value: 'activity:visit', label: 'Activité · Visite' },
  { value: 'activity:meeting', label: 'Activité · Réunion' },
  { value: 'talk:lecture', label: 'Conférence' },
  { value: 'talk:encounter', label: 'Rencontre' },
  { value: 'stage:show', label: 'Spectacle sur place' },
  { value: 'stage:comedy', label: 'Spectacle sur place · Humour' },
  { value: 'stage:hypnosis', label: 'Spectacle sur place · Hypnose' },
  { value: 'screening:film_lecture', label: 'Ciné-conférence' },
  { value: 'screening:surprise', label: 'Film surprise' },
  { value: 'hidden:rental', label: 'Hors programme · Location, privatisation' },
  { value: 'hidden:closure', label: 'Hors programme · Salle fermée' },
  { value: 'hidden:technical', label: 'Hors programme · Entrée technique' },
]

/** Admin label of a class token: « Film » for null. */
export function nonFilmTokenLabel(token: string | null): string {
  if (token === null) return 'Film'
  return (
    nonFilmTokenOptions.find((option) => option.value === token)?.label ?? token
  )
}

export function isNonFilmToken(value: string): boolean {
  return nonFilmTokenOptions.some((option) => option.value === value)
}
