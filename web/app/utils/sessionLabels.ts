import type { SessionLabel } from '~/types/api'
import { ADVANCE_SCREENING_LABEL } from './nonFilm.ts'

export const labelNames = {
  film_team: 'Équipe du film',
  debate: 'Ciné-débat',
  cine_club: 'Ciné-club',
  relaxed: 'Ciné-relax',
  cine_concert: 'Ciné-concert',
} satisfies Record<SessionLabel, string>

/** What the cinema adds to one session: « Équipe du film », « Ciné-club »… */
export function sessionLabelNames(
  labels: readonly SessionLabel[] | null | undefined,
): string[] {
  // A label added to the API later has no name here yet.
  return (labels ?? []).flatMap((label) => labelNames[label] ?? [])
}

/** Everything that sets one session of a film apart, « Avant-première » first. */
export function sessionNotes(session: {
  advance_screening?: boolean
  labels?: readonly SessionLabel[]
}): string[] {
  const names = sessionLabelNames(session.labels)
  return session.advance_screening ? [ADVANCE_SCREENING_LABEL, ...names] : names
}

/** The same names at the end of an accessible name: « , Équipe du film ». */
export function spokenNotes(names: readonly string[]): string {
  return names.map((name) => `, ${name}`).join('')
}
