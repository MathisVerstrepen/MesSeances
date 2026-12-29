import type { HouseSelection, SessionLabel, SpecialLabel } from '~/types/api'
import { ADVANCE_SCREENING_LABEL } from './nonFilm.ts'
import { isPremiumRoom, PREMIUM_LABEL } from './premiumRooms.ts'

export const specialLabelNames = {
  film_team: 'Équipe du film',
  debate: 'Ciné-débat',
  cine_club: 'Ciné-club',
  relaxed: 'Ciné-relax',
  cine_concert: 'Ciné-concert',
} satisfies Record<SpecialLabel, string>

// The names the chains use, so a session reads as it does on their own sites.
const houseSelectionNames = {
  ugc_culte: 'UGC Culte',
  ugc_family: 'UGC Family',
  ugc_decouvre: 'UGC Découvre',
  ugc_frissonne: 'UGC Frissonne',
  ugc_docs: 'UGC Docs',
  kinepolis_kultissime: 'Kultissime',
  kinepolis_classiques: 'Les Classiques',
  kinepolis_tout_petits: 'Séance Tout-petits',
  kinepolis_matinee_magique: 'Matinée Magique',
  kinepolis_cine_dailleurs: 'Ciné d’Ailleurs',
  pathe_autre_regard: 'L’Autre Regard',
  mk2_jeunesse: 'mk2 Jeunesse',
  mk2_revelation: 'mk2 Révélation',
  cineville_cultissime: 'Cultissime',
  cineville_cultanim: 'Cult’Anim',
  cineville_japanimation: 'Japanimation',
  cineville_je_decouvre_le_cinema: 'Je découvre le cinéma',
  cineville_bambino: 'Ciné-Bambino',
  cineville_vendredi_frissons: 'Vendredi Frissons',
  telerama: 'Festival Télérama',
  pathe_mini_seance: 'Ma mini-séance',
  pathe_cine_hits: 'Séance Ciné Hits',
  hanabi: 'Saisons Hanabi',
  cine_culte: 'Ciné-culte',
  young_audience: 'Jeune public',
} satisfies Record<HouseSelection, string>

const labelNames = {
  ...specialLabelNames,
  ...houseSelectionNames,
} satisfies Record<Exclude<SessionLabel, 'premium_room'>, string>

/**
 * What the cinema adds to one session: « Équipe du film », « UGC Culte »… A
 * premium room is written beside the room instead.
 */
export function sessionLabelNames(
  labels: readonly SessionLabel[] | null | undefined,
): string[] {
  // A label added to the API later has no name here yet.
  return (labels ?? []).flatMap((label) =>
    label === 'premium_room' ? [] : (labelNames[label] ?? []),
  )
}

const youngAudienceSelections: ReadonlySet<SessionLabel> = new Set([
  'ugc_family',
  'kinepolis_tout_petits',
  'kinepolis_matinee_magique',
  'pathe_mini_seance',
  'mk2_jeunesse',
  'cineville_je_decouvre_le_cinema',
  'cineville_bambino',
  'young_audience',
] satisfies HouseSelection[])

/** Whether a label names a programme for children, whatever the chain. */
export function isForYoungAudience(label: SessionLabel): boolean {
  return youngAudienceSelections.has(label)
}

/** Whether a label sets its session apart; a house selection does not. */
export function isSpecialLabel(label: SessionLabel): label is SpecialLabel {
  return Object.hasOwn(specialLabelNames, label)
}

/** Everything written on one session of a film, « Avant-première » first. */
export function sessionNotes(session: {
  advance_screening?: boolean
  labels?: readonly SessionLabel[]
}): string[] {
  const names = sessionLabelNames(session.labels)
  return session.advance_screening ? [ADVANCE_SCREENING_LABEL, ...names] : names
}

/**
 * The same names at the end of an accessible name, after a premium room:
 * « , salle Premium, Équipe du film ».
 */
export function spokenNotes(
  names: readonly string[],
  labels?: readonly SessionLabel[] | null,
): string {
  const room = isPremiumRoom(labels) ? [`salle ${PREMIUM_LABEL}`] : []
  return [...room, ...names].map((name) => `, ${name}`).join('')
}
