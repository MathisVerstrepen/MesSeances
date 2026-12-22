import type {
  Movie,
  SessionLabel,
  SpecialFilter,
  SpecialScreening,
} from '~/types/api'
import { ADVANCE_SCREENING_LABEL, specialScreeningLabels } from './nonFilm.ts'
import {
  isForYoungAudience,
  isSpecialLabel,
  specialLabelNames,
} from './sessionLabels.ts'

/** Values of the « Séances spéciales » list; 'ALL' filters nothing. */
export type SpecialChoice = 'ALL' | SpecialFilter

const specialNames = {
  advance_screening: ADVANCE_SCREENING_LABEL,
  ...specialLabelNames,
  ...specialScreeningLabels,
  classics: 'Classiques et cultes',
  young_audience: 'Jeune public',
} satisfies Record<Exclude<SpecialFilter, 'any'>, string>

export const specialOptions: ReadonlyArray<{
  value: SpecialChoice
  label: string
}> = [
  { value: 'ALL', label: 'Toutes les séances' },
  { value: 'any', label: 'Séances spéciales seulement' },
  // SAFETY: specialNames is keyed by exactly these filter values.
  ...(Object.entries(specialNames) as [SpecialFilter, string][]).map(
    ([value, label]) => ({ value, label }),
  ),
]
export const specialValues: readonly SpecialChoice[] = specialOptions.map(
  (option) => option.value,
)

/** Name of an applied filter: « Séances spéciales », « Ciné-club »… */
export function specialFilterName(filter: SpecialFilter): string {
  return filter === 'any' ? 'Séances spéciales' : specialNames[filter]
}

/** Same rule as the `special` parameter of the slot search. */
export function matchesSpecial(
  session: {
    advance_screening?: boolean
    classic?: boolean
    labels?: readonly SessionLabel[]
    movie: Pick<Movie, 'special_screening'>
  },
  choice: SpecialChoice,
): boolean {
  if (choice === 'ALL') return true
  if (choice === 'classics') return session.classic === true
  if (choice === 'young_audience')
    return (session.labels ?? []).some(isForYoungAudience)
  const names: Array<SpecialFilter | SpecialScreening> = (
    session.labels ?? []
  ).filter(isSpecialLabel)
  if (session.advance_screening) names.push('advance_screening')
  if (session.movie.special_screening)
    names.push(session.movie.special_screening)
  return choice === 'any' ? names.length > 0 : names.includes(choice)
}

/** Why a programme is empty once this filter is applied. */
export function emptySpecialMessage(
  filter: SpecialFilter,
  withFormat: boolean,
): string {
  const kind =
    filter === 'any'
      ? 'Aucune séance spéciale'
      : `Aucune séance « ${specialNames[filter]} »`
  return `${kind}${withFormat ? ' pour ce format' : ''} à cette date.`
}
