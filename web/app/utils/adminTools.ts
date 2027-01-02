import { normalizeLocalMovieTitle } from './adminLocalMovieGroups.ts'

export const ADMIN_TOOL_GROUPS = ['Séances', 'Films', 'Cinémas'] as const
export type AdminToolGroup = (typeof ADMIN_TOOL_GROUPS)[number]

/** The admin pages, in the order of the home page and of its digits. */
export const ADMIN_TOOLS = [
  {
    key: 'sync',
    group: 'Séances',
    path: '/admin/sync',
    name: 'Synchronisation des séances',
    menuName: 'Synchronisation',
  },
  {
    key: 'sources',
    group: 'Séances',
    path: '/admin/sync-sources',
    name: 'Cinémas sources',
    menuName: 'Cinémas sources',
  },
  {
    key: 'schedules',
    group: 'Séances',
    path: '/admin/sync-schedules',
    name: 'Planification',
    menuName: 'Planification',
  },
  {
    key: 'quality',
    group: 'Séances',
    path: '/admin/data-quality',
    name: 'Qualité des données',
    menuName: 'Qualité des données',
  },
  {
    key: 'identities',
    group: 'Films',
    path: '/admin/tmdb-matches',
    name: 'Identités des films',
    menuName: 'Identités des films',
  },
  {
    key: 'releases',
    group: 'Films',
    path: '/admin/upcoming-movies',
    name: 'Revue des sorties',
    menuName: 'Revue des sorties',
  },
  {
    key: 'movies',
    group: 'Films',
    path: '/admin/movies',
    name: 'Métadonnées des films',
    menuName: 'Métadonnées des films',
  },
  {
    key: 'ratings',
    group: 'Films',
    path: '/admin/ratings',
    name: 'Notes des films',
    menuName: 'Notes des films',
  },
  {
    key: 'images',
    group: 'Cinémas',
    path: '/admin/cinemas',
    name: 'Images des cinémas',
    menuName: 'Images des cinémas',
  },
  {
    key: 'locations',
    group: 'Cinémas',
    path: '/admin/theater-locations',
    name: 'Localisations des cinémas',
    menuName: 'Localisations',
  },
  {
    key: 'accounts',
    group: 'Cinémas',
    path: '/admin/accounts',
    name: 'Comptes',
    menuName: 'Comptes',
  },
] as const satisfies readonly {
  key: string
  group: AdminToolGroup
  path: string
  name: string
  menuName: string
}[]

export type AdminTool = (typeof ADMIN_TOOLS)[number]
export type AdminToolKey = AdminTool['key']

export interface AdminLink {
  path: string
  query?: Record<string, string>
}

/** Tools whose name holds every typed word, or the start of one: « plan ». */
export function findAdminTools(search: string): AdminTool[] {
  const typed = normalizeLocalMovieTitle(search).split(' ').filter(Boolean)
  if (!typed.length) return []
  return ADMIN_TOOLS.filter((tool) => {
    const words = normalizeLocalMovieTitle(tool.name).split(' ')
    return typed.every((part) => words.some((word) => word.startsWith(part)))
  })
}

/** Pages with a digit on the home page: « 1 » to « 9 », then « 0 ». */
export const ADMIN_TOOL_DIGITS = 10

/** « 1 » to « 9 » on the home page, then « 0 » for the tenth page. */
export function adminToolOfDigit(key: string): AdminTool | undefined {
  return /^\d$/.test(key)
    ? ADMIN_TOOLS[(Number(key) || ADMIN_TOOL_DIGITS) - 1]
    : undefined
}
