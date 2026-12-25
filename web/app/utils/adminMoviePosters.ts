import type { AdminMovieItem, AdminMoviePoster } from '../types/api.ts'
import {
  adminMovieFieldValue,
  isAdminMovieFieldOverridden,
  type AdminMovieDraft,
} from './adminMovies.ts'
import { safePosterUrl } from './safeImageUrl.ts'

const posterGroupLabels = {
  all: 'Toutes',
  fr: 'FR',
  en: 'EN',
  none: 'Sans texte',
  other: 'Autres',
} as const

export type AdminMoviePosterGroup = keyof typeof posterGroupLabels

const posterGroups = ['all', 'fr', 'en', 'none', 'other'] as const

function inGroup(poster: AdminMoviePoster, group: AdminMoviePosterGroup) {
  if (group === 'all') return true
  if (group === 'none') return poster.language === null
  if (group === 'other')
    return (
      poster.language !== null &&
      poster.language !== 'fr' &&
      poster.language !== 'en'
    )
  return poster.language === group
}

/** Language filters with their number of posters; empty groups are left out. */
export function adminMoviePosterGroups(posters: readonly AdminMoviePoster[]) {
  return posterGroups
    .map((value) => ({
      value,
      label: posterGroupLabels[value],
      count: posters.filter((poster) => inGroup(poster, value)).length,
    }))
    .filter((group) => group.value === 'all' || group.count > 0)
}

export interface AdminMoviePosterChoice {
  /** Null for the automatic poster, which restores the field. */
  url: string | null
  image: string | null
  automatic: boolean
  /** Key that picks the poster, for the first ten. */
  digit: number | null
  caption: string
  label: string
  selected: boolean
}

export function posterLanguage(poster: AdminMoviePoster | undefined): string {
  return poster?.language?.toUpperCase() ?? 'Sans texte'
}

export function findAdminMoviePoster(
  posters: readonly AdminMoviePoster[],
  url: string | null,
): AdminMoviePoster | undefined {
  const safeUrl = safePosterUrl(url)
  return safeUrl
    ? posters.find((poster) => safePosterUrl(poster.url) === safeUrl)
    : undefined
}

/**
 * The automatic poster first, as number 0, then the TMDB posters in their TMDB
 * order without it. Digits follow the filtered list.
 */
export function adminMoviePosterChoices(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  posters: readonly AdminMoviePoster[],
  group: AdminMoviePosterGroup,
): AdminMoviePosterChoice[] {
  const automatic = item.automatic.poster_url
  const current = adminMovieFieldValue(item, draft, 'poster_url')
  const currentUrl = Array.isArray(current)
    ? null
    : safePosterUrl(current === null ? null : String(current))
  const automaticUrl = safePosterUrl(automatic)
  const choices: AdminMoviePosterChoice[] = []
  if (automatic || isAdminMovieFieldOverridden(item, draft, 'poster_url')) {
    const known = findAdminMoviePoster(posters, automatic)
    const detail = automatic ? (known ? posterLanguage(known) : '') : 'Vide'
    choices.push({
      url: null,
      image: automatic,
      automatic: true,
      digit: 0,
      caption: detail ? `Auto · ${detail}` : 'Auto',
      label: `Affiche automatique${detail ? `, ${detail}` : ''}`,
      selected: current === automatic,
    })
  }
  const listed = posters.filter(
    (poster) =>
      inGroup(poster, group) &&
      (!automaticUrl || safePosterUrl(poster.url) !== automaticUrl),
  )
  for (const [index, poster] of listed.entries()) {
    const language = posterLanguage(poster)
    choices.push({
      url: poster.url,
      image: poster.url,
      automatic: false,
      digit: index < 9 ? index + 1 : null,
      caption: poster.language ? `${language} · ${poster.width}` : language,
      label: `Affiche ${index + 1}, ${language}, ${poster.width} × ${poster.height}`,
      selected: safePosterUrl(poster.url) === currentUrl,
    })
  }
  return choices
}
