import type { AdminSyncScheduleTarget, Provider } from '../types/api.ts'

export const ADMIN_SYNC_SCHEDULE_PROVIDERS = [
  'ugc',
  'kinepolis',
  'pathe',
  'cgr',
  'megarama',
  'cineville',
  'mk2',
  'cinewest',
  'grandecran',
  'noecinemas',
  'veo',
  'majestic',
  'cineode',
  'cinemovida',
  'ocine',
  'ticketingcine',
  'scare',
  'webedia',
  'cotecine',
  'cinedigital',
  'notrebilletterie',
  'cinemasites',
  'arinasoft',
] as const satisfies readonly Provider[]

export const ADMIN_SYNC_SCHEDULE_TARGETS: readonly AdminSyncScheduleTarget[] = [
  ...ADMIN_SYNC_SCHEDULE_PROVIDERS,
  'tmdb_metadata_refresh',
  'tmdb_upcoming_movies',
]

export const ADMIN_SYNC_SCHEDULE_TARGET_LABELS = {
  ugc: 'UGC',
  kinepolis: 'Kinepolis',
  pathe: 'Pathé',
  cgr: 'CGR',
  megarama: 'Megarama',
  cineville: 'Cinéville',
  mk2: 'MK2',
  cinewest: 'Cinewest',
  grandecran: 'Grand Ecran',
  noecinemas: 'Noé Cinémas',
  veo: 'Véo Cinémas',
  majestic: 'Majestic Cinémas',
  cineode: 'Cinéode',
  cinemovida: 'Ciné-Movida',
  ocine: 'Ociné',
  ticketingcine: 'TicketingCiné',
  scare: 'SCARE',
  webedia: 'Webedia',
  cotecine: 'Cotecine',
  cinedigital: 'Ciné Digital',
  notrebilletterie: 'Notre-Billetterie',
  cinemasites: 'Sites de cinémas',
  arinasoft: 'ArinaSoft',
  tmdb_metadata_refresh: 'Métadonnées TMDB',
  tmdb_upcoming_movies: 'TMDB - Prochainement',
} satisfies Record<AdminSyncScheduleTarget, string>

export function isAdminSyncScheduleProvider(
  target: AdminSyncScheduleTarget,
): target is Provider {
  return ADMIN_SYNC_SCHEDULE_PROVIDERS.some((provider) => provider === target)
}
