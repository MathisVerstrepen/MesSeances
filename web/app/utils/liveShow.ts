import type { LiveShow, LiveShowInstitution, LiveShowKind } from '~/types/api'

const kindLabels = {
  opera: 'Opéra',
  ballet: 'Ballet',
  theatre: 'Théâtre',
  concert: 'Concert',
  show: 'Spectacle',
} satisfies Record<LiveShowKind, string>

const institutionLabels = {
  'comedie-francaise': 'Comédie-Française',
  'opera-de-paris': 'Opéra de Paris',
  'royal-ballet-opera': 'Royal Ballet and Opera',
  'metropolitan-opera': 'Metropolitan Opera',
  bolshoi: 'Bolchoï',
  glyndebourne: 'Glyndebourne',
  'national-theatre': 'National Theatre',
} satisfies Record<LiveShowInstitution, string>

/** Kind of a live show (Opéra, Ballet…), or '' for a film or an unknown kind. */
export function liveShowKindLabel(show: LiveShow | null | undefined): string {
  return show ? kindLabels[show.kind] : ''
}

/** Kind and institution of a live show: « Théâtre · Comédie-Française ». */
export function liveShowLabel(show: LiveShow | null | undefined): string {
  const kind = liveShowKindLabel(show)
  if (!kind) return ''
  const institution = show?.institution
    ? institutionLabels[show.institution]
    : undefined
  return institution ? `${kind} · ${institution}` : kind
}
