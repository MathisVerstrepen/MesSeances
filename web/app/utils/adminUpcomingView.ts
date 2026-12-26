import type {
  AdminUpcomingMovie,
  FrenchReleaseRow,
  UpcomingReviewDecision,
} from '../types/api.ts'
import { countLabel, formatCount } from './adminTmdbReview.ts'
import {
  frenchReleaseTypeLabels,
  upcomingReviewGroups,
  upcomingReviewReasonLabels,
} from './adminUpcomingMovies.ts'

// ------------------------------------------------------------------ dates

const day = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  day: 'numeric',
  month: 'short',
})
const dayWithYear = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'UTC',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})
const parisDay = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Europe/Paris',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})
const parisTime = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  hour: '2-digit',
  minute: '2-digit',
})

/** Calendar date in Paris, as YYYY-MM-DD. */
export function parisDate(now: Date): string {
  return parisDay.format(now)
}

/** « 25 déc. », and « 8 janv. 2027 » in another year than today's. */
export function shortDate(date: string, today: string): string {
  const value = new Date(`${date}T00:00:00Z`)
  if (Number.isNaN(value.getTime())) return date
  return (date.slice(0, 4) === today.slice(0, 4) ? day : dayWithYear).format(
    value,
  )
}

/** « 14:33 » today, « 24 déc. 00:32 » another day, in Paris time. */
export function shortMoment(moment: string, now: Date): string {
  const value = new Date(moment)
  if (Number.isNaN(value.getTime())) return ''
  const today = parisDate(now)
  const date = parisDate(value)
  const time = parisTime.format(value)
  return date === today ? time : `${shortDate(date, today)} ${time}`
}

/** « à 14:33 » today, « le 24 déc. à 00:32 » another day. */
export function momentPhrase(moment: string, now: Date): string {
  const time = shortMoment(moment, now)
  const cut = time.lastIndexOf(' ')
  return cut < 0
    ? `à ${time}`
    : `le ${time.slice(0, cut)} à ${time.slice(cut + 1)}`
}

// ------------------------------------------------------- French release rows

/** Notes that made the film reviewed, as the server recognizes them. */
const signalNotes = {
  broadcaster_theatrical_note:
    /(?<![\p{L}\p{N}_])(?:france\s+(?:2|3|4|5|24)|france\s*\.\s*tv|france\s+t[ée]l[ée]visions?|franceinfo|arte|tf1|tmc|m6|w9|canal\+|c8|cstar|bfm|rtl|europe\s+1|rfi|radio\s+france|public\s+s[ée]nat|lcp|tv5)(?![\p{L}\p{N}_])/iu,
  single_screening_note:
    /(?<![\p{L}\p{N}_])(?:séance unique|projection unique|une seule séance|séance exceptionnelle|séance spéciale)(?![\p{L}\p{N}_])/iu,
} as const

export interface NotePart {
  text: string
  signal: boolean
}

/** Note cut around the words that signalled the film. */
export function noteParts(
  note: string,
  reasons: AdminUpcomingMovie['reason_codes'],
): NotePart[] {
  for (const reason of [
    'single_screening_note',
    'broadcaster_theatrical_note',
  ] as const) {
    const match = reasons.includes(reason) && signalNotes[reason].exec(note)
    if (!match) continue
    const end = match.index + match[0].length
    return [
      { text: note.slice(0, match.index), signal: false },
      { text: match[0], signal: true },
      { text: note.slice(end), signal: false },
    ].filter((part) => part.text)
  }
  return note ? [{ text: note, signal: false }] : []
}

export interface ReleaseView {
  label: string
  date: string
  note: NotePart[]
  /** Out of cinemas on the release day or before it. */
  early: boolean
  /** Date to write: a cinema date equal to the release says nothing new. */
  dated: boolean
  theatrical: boolean
}

function releaseView(
  movie: AdminUpcomingMovie,
  release: FrenchReleaseRow,
): ReleaseView {
  const theatrical = release.type === 2 || release.type === 3
  return {
    label: frenchReleaseTypeLabels[release.type],
    date: release.date,
    note: noteParts(release.note, theatrical ? movie.reason_codes : []),
    early:
      release.type >= 4 &&
      !!movie.french_release_date &&
      release.date <= movie.french_release_date,
    dated: !theatrical || release.date !== movie.french_release_date,
    theatrical,
  }
}

/** Dates of the row: cinemas first, without the festivals. */
export function rowReleases(movie: AdminUpcomingMovie): ReleaseView[] {
  const views = movie.french_releases
    .filter((release) => release.type !== 1)
    .map((release) => releaseView(movie, release))
  return [
    ...views.filter((view) => view.theatrical),
    ...views.filter((view) => !view.theatrical),
  ]
}

/** Every date of the film, oldest first. */
export function filmReleases(movie: AdminUpcomingMovie): ReleaseView[] {
  return movie.french_releases
    .map((release) => releaseView(movie, release))
    .sort((left, right) => left.date.localeCompare(right.date))
}

/** Signals no date shows by itself, in full. */
export function filmSignals(movie: AdminUpcomingMovie): string[] {
  return movie.reason_codes
    .filter((reason) => reason !== 'non_theatrical_before_or_same_day')
    .map((reason) => upcomingReviewReasonLabels[reason])
}

// --------------------------------------------------------------- film facts

export function filmPeople(movie: AdminUpcomingMovie): string {
  return [movie.directors.join(', '), movie.genres.slice(0, 2).join(', ')]
    .filter(Boolean)
    .join(' · ')
}

export interface ScreeningsView {
  count: string
  theaters: string
  /** « 45 à venir », or « Terminées ». */
  rest: string
}

export function rowScreenings(
  movie: AdminUpcomingMovie,
): ScreeningsView | null {
  const { total, theaters, upcoming } = movie.screenings
  if (!total) return null
  return {
    count: formatCount(total),
    theaters: countLabel(theaters, 'cinéma'),
    rest: upcoming ? `${formatCount(upcoming)} à venir` : 'Terminées',
  }
}

/** « du 26 nov. au 17 janv. », or a single day. */
export function screeningPeriod(
  movie: AdminUpcomingMovie,
  today: string,
): string {
  const { first_date: first, last_date: last } = movie.screenings
  if (!first || !last) return ''
  if (first === last) return `le ${shortDate(first, today)}`
  return `du ${shortDate(first, today)} au ${shortDate(last, today)}`
}

/** Third line of a film on a narrow screen, after its runtime. */
export function cardFacts(movie: AdminUpcomingMovie, today: string): string {
  return [
    movie.french_release_date
      ? shortDate(movie.french_release_date, today)
      : 'sans date',
    movie.screenings.total
      ? countLabel(movie.screenings.total, 'séance')
      : 'aucune séance',
  ].join(' · ')
}

// ------------------------------------------------------------ public effect

/** Where the film is listed now, unless it is excluded. */
function publicList(
  movie: AdminUpcomingMovie,
  today: string,
): 'Prochainement' | 'Déjà sortis' | null {
  if (movie.group === 'screened' || movie.group === 'unscreened')
    return 'Déjà sortis'
  if (!movie.active || !movie.french_release_date) return null
  if (movie.in_window) return 'Prochainement'
  // A film of the current week is listed from its release day; one released
  // later than the window is not listed yet.
  const nextWeek = new Date(`${today}T00:00:00Z`)
  nextWeek.setUTCDate(nextWeek.getUTCDate() + 7)
  return movie.french_release_date < nextWeek.toISOString().slice(0, 10)
    ? 'Déjà sortis'
    : null
}

export interface SiteEffect {
  label: string
  detail: string
  kept: string
  excluded: string
  removed: boolean
}

/** What each decision changes on the public site. */
export function filmSiteEffects(
  movie: AdminUpcomingMovie,
  today: string,
): SiteEffect[] {
  const list = publicList(movie, today)
  const effects: SiteEffect[] = []
  if (list)
    effects.push({
      label: list,
      detail: '',
      kept:
        list === 'Déjà sortis' &&
        movie.group === 'upcoming' &&
        movie.french_release_date
          ? `Dès le ${shortDate(movie.french_release_date, today)}`
          : 'Visible',
      excluded: 'Retiré',
      removed: true,
    })
  if (movie.screenings.upcoming_advance)
    effects.push({
      label: 'Badge avant-première',
      detail: countLabel(movie.screenings.upcoming_advance, 'séance'),
      kept: 'Visible',
      excluded: 'Retiré',
      removed: true,
    })
  effects.push({
    label: 'Page du film et séances',
    detail: '',
    kept: 'Visible',
    excluded: 'Visible',
    removed: false,
  })
  return effects
}

/** The same for a batch, counted by public list. */
export function lotSiteEffects(
  movies: readonly AdminUpcomingMovie[],
  today: string,
): SiteEffect[] {
  const plural = (count: number, word: string) =>
    `${formatCount(count)} ${word}${count > 1 ? 's' : ''}`
  const effects: SiteEffect[] = []
  const add = (label: string, count: number) => {
    if (!count) return
    effects.push({
      label,
      detail: '',
      kept: plural(count, 'visible'),
      excluded: plural(count, 'retiré'),
      removed: true,
    })
  }
  for (const list of ['Prochainement', 'Déjà sortis'] as const)
    add(
      list,
      movies.filter((movie) => publicList(movie, today) === list).length,
    )
  add(
    'Badge avant-première',
    movies.filter((movie) => movie.screenings.upcoming_advance).length,
  )
  effects.push({
    label: 'Pages des films',
    detail: '',
    kept: 'Visibles',
    excluded: 'Visibles',
    removed: false,
  })
  return effects
}

// ----------------------------------------------------------------- sections

export interface ReviewSection<T> {
  group: AdminUpcomingMovie['group']
  label: string
  rows: T[]
}

/** Rows cut by group; a page may start in the middle of one. */
export function reviewSections<T extends { movie: AdminUpcomingMovie }>(
  rows: readonly T[],
): ReviewSection<T>[] {
  return upcomingReviewGroups
    .map(({ value, section }) => ({
      group: value,
      label: section,
      rows: rows.filter((row) => row.movie.group === value),
    }))
    .filter((section) => section.rows.length)
}

const outcomes = {
  approved: ['gardé', 'gardés'],
  excluded: ['exclu', 'exclus'],
  unreviewed: ['remis à examiner', 'remis à examiner'],
} satisfies Record<UpcomingReviewDecision, [string, string]>

/** « « King » gardé », « 12 films exclus ». */
export function decisionSummary(
  decision: UpcomingReviewDecision,
  titles: readonly string[],
): string {
  return titles.length === 1
    ? `« ${titles[0]} » ${outcomes[decision][0]}`
    : `${formatCount(titles.length)} films ${outcomes[decision][1]}`
}

/** Columns shared by the header of the table and its rows. */
export const upcomingRowColumns =
  'grid items-center gap-x-[9px] pr-4 pl-6 grid-cols-[18px_30px_minmax(0,1fr)_54px_84px_108px_132px] xl:grid-cols-[18px_30px_minmax(190px,250px)_54px_84px_minmax(0,1fr)_100px_136px] min-[100rem]:gap-x-3 min-[100rem]:pr-6 min-[100rem]:grid-cols-[18px_30px_minmax(220px,390px)_62px_88px_minmax(0,1fr)_128px_164px]'

// ----------------------------------------------------------------- keyboard

export type UpcomingShortcut =
  | 'previous'
  | 'next'
  | 'keep'
  | 'exclude'
  | 'undo'
  | 'check'
  | 'search'
  | 'confirm'
  | 'escape'

export interface UpcomingShortcutContext {
  /** Focus is in a text field or a select. */
  typing: boolean
  /** Focus is on a control with its own Enter and Space, such as a button. */
  onControl: boolean
  /** Focus is on a control with its own arrows, such as a tab. */
  onArrows: boolean
  /** A dialog or a menu is open and handles its own keys. */
  blocked: boolean
}

/** What a key press asks for, or null when it is not for the page. */
export function upcomingShortcut(
  event: Pick<
    KeyboardEvent,
    'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'repeat'
  >,
  context: UpcomingShortcutContext,
): UpcomingShortcut | null {
  if (event.ctrlKey || event.metaKey || event.altKey || context.blocked)
    return null
  if (event.key === 'Escape') return 'escape'
  if (context.typing) return null
  if (event.key === 'ArrowUp') return context.onArrows ? null : 'previous'
  if (event.key === 'ArrowDown') return context.onArrows ? null : 'next'
  // A key held down must not decide several films in a row.
  if (event.repeat) return null
  if (event.key === 'Enter') return context.onControl ? null : 'confirm'
  if (event.key === ' ') return context.onControl ? null : 'check'
  if (event.key === '/') return 'search'
  switch (event.key.toLowerCase()) {
    case 'g':
      return 'keep'
    case 'e':
      return 'exclude'
    case 'z':
      return 'undo'
    default:
      return null
  }
}
