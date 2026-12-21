import type {
  Movie,
  NonFilm,
  NonFilmCategory,
  NonFilmKind,
  TimelineResponse,
} from '~/types/api'

const categoryLabels = {
  activity: 'Activité',
} satisfies Record<NonFilmCategory, string>

const kindLabels = {
  game: 'Jeu',
  workshop: 'Atelier',
  animation: 'Animation',
  exhibition: 'Exposition',
  visit: 'Visite',
  meeting: 'Réunion',
} satisfies Record<NonFilmKind, string>

/** Category and kind of a non-film session: « Activité · Jeu ». */
export function nonFilmLabel(value: NonFilm | null | undefined): string {
  if (!value) return ''
  const category = categoryLabels[value.category] ?? ''
  const kind = kindLabels[value.kind]
  return category && kind ? `${category} · ${kind}` : category
}

/** Categories an account can remove from its views, in display order. */
export const hideableNonFilmCategories: ReadonlyArray<{
  value: NonFilmCategory
  label: string
  description: string
}> = [
  {
    value: 'activity',
    label: 'Activités',
    description:
      'Jeux, quiz, réalité virtuelle, ateliers, visites et autres activités proposées par les cinémas.',
  },
]

export function isNonFilmCategory(value: string): value is NonFilmCategory {
  return hideableNonFilmCategories.some((category) => category.value === value)
}

/** Whether the account hides this film's kind of non-film session. */
export function hiddenNonFilm(
  movie: Pick<Movie, 'non_film'> | null | undefined,
  hidden: ReadonlySet<NonFilmCategory>,
): boolean {
  const category = movie?.non_film?.category
  return !!category && hidden.has(category)
}

/** A timeline without the sessions of the hidden non-film categories. */
export function withoutHiddenNonFilm(
  value: TimelineResponse,
  hidden: ReadonlySet<NonFilmCategory>,
): TimelineResponse {
  if (hidden.size === 0) return value
  return {
    ...value,
    theaters: value.theaters
      .map((theater) => ({
        ...theater,
        showtimes: theater.showtimes.filter(
          (showtime) => !hiddenNonFilm(showtime.movie, hidden),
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
