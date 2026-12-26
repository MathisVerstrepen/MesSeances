import type {
  MovieRating,
  MovieScore,
  RatingKey,
  RatingWeight,
  RatingWeights,
} from '~/types/ratings'

/** Every rating, in display order. */
export const ratingKeys = [
  'allocine_press',
  'allocine_audience',
  'ugc',
  'senscritique',
  'imdb',
  'letterboxd',
] as const satisfies readonly RatingKey[]

export const ratingLabels = {
  allocine_press: 'AlloCiné presse',
  allocine_audience: 'AlloCiné spectateurs',
  ugc: 'UGC',
  senscritique: 'SensCritique',
  imdb: 'IMDb',
  letterboxd: 'Letterboxd',
} satisfies Record<RatingKey, string>

export const defaultRatingWeights: Readonly<RatingWeights> = {
  allocine_press: 'normal',
  allocine_audience: 'normal',
  ugc: 'normal',
  senscritique: 'normal',
  imdb: 'normal',
  letterboxd: 'normal',
}

const factors = {
  ignored: 0,
  half: 0.5,
  normal: 1,
  double: 2,
} satisfies Record<RatingWeight, number>

/** Films of the « 7,5 et plus » filter have this average at least. */
export const WELL_RATED = 7.5
/** The filter in an address: `rating=7.5`. */
export const wellRatedQueryValue = String(WELL_RATED)
export const wellRatedLabel = '7,5 et plus'

/** `score` as the API gives it: the average is already rounded. */
export function isWellRated(score: MovieScore | null | undefined): boolean {
  return !!score && score.average >= WELL_RATED
}

/** Below these counts a rating is shown but does not count. */
const minimumCounts = { press: 5, audience: 20 }

export interface RatingLine {
  rating: MovieRating
  label: string
  /** The score out of 10. */
  outOf10: number
  weight: RatingWeight
  /** Too few votes to count. */
  scarce: boolean
  counted: boolean
}

export interface RatingSummary {
  lines: RatingLine[]
  counted: RatingLine[]
  /** Average out of 10, null when the weights ignore every rating. */
  average: number | null
  /** The same average with every rating counting once. */
  defaultAverage: number
  /** Whether the weights treat the ratings of this film differently. */
  custom: boolean
}

function weightedAverage(
  lines: readonly RatingLine[],
  weight: (line: RatingLine) => number,
): number | null {
  let sum = 0
  let total = 0
  for (const line of lines) {
    sum += weight(line) * line.outOf10
    total += weight(line)
  }
  return total > 0 ? sum / total : null
}

/** Null when a film has no rating with enough votes: nothing is shown. */
export function summarizeRatings(
  ratings: readonly MovieRating[],
  weights: Readonly<RatingWeights>,
): RatingSummary | null {
  const lines = ratings
    .filter((rating) => rating.key in ratingLabels)
    .map((rating): RatingLine => {
      const weight = weights[rating.key]
      const scarce = rating.count < minimumCounts[rating.kind]
      return {
        rating,
        label: ratingLabels[rating.key],
        outOf10: (rating.score / rating.scale) * 10,
        weight,
        scarce,
        counted: !scarce && weight !== 'ignored',
      }
    })
  const enough = lines.filter((line) => !line.scarce)
  const defaultAverage = weightedAverage(enough, () => 1)
  if (defaultAverage === null) return null
  return {
    lines,
    counted: lines.filter((line) => line.counted),
    average: weightedAverage(enough, (line) => factors[line.weight]),
    defaultAverage,
    custom:
      enough[0]!.weight === 'ignored' ||
      enough.some((line) => line.weight !== enough[0]!.weight),
  }
}

/** Percentage of the average each rating holds on a film that has them all. */
export function ratingShares(weights: Readonly<RatingWeights>) {
  const total = ratingKeys.reduce((sum, key) => sum + factors[weights[key]], 0)
  const share = (key: RatingKey) => (factors[weights[key]] / total) * 100
  return {
    allocine_press: share('allocine_press'),
    allocine_audience: share('allocine_audience'),
    ugc: share('ugc'),
    senscritique: share('senscritique'),
    imdb: share('imdb'),
    letterboxd: share('letterboxd'),
  } satisfies Record<RatingKey, number>
}

/** « 7,2 », « 10 », or a dash without an average. */
export function formatAverage(value: number | null): string {
  if (value === null) return '–'
  // The tiny margin keeps a half such as 6.65 from rounding down.
  const tenths = Math.round(value * 10 + 1e-9)
  return tenths === 100 ? '10' : (tenths / 10).toFixed(1).replace('.', ',')
}

/** A score as its site writes it: one decimal, or two on Letterboxd. */
export function formatScore(score: number): string {
  const oneDecimal = Math.abs(score * 10 - Math.round(score * 10)) < 1e-6
  return score.toFixed(oneDecimal ? 1 : 2).replace('.', ',')
}

export function formatRatingCount({ kind, count }: MovieRating): string {
  const unit = kind === 'press' ? 'critique' : 'vote'
  return `${count.toLocaleString('fr-FR')} ${unit}${count > 1 ? 's' : ''}`
}

const compactCount = new Intl.NumberFormat('fr-FR', { notation: 'compact' })

/**
 * Votes behind an average, without the press reviews: « 9 412 votes », then
 * « 531 k votes » and « 9,8 M votes ».
 */
export function formatVoteTotal(lines: readonly RatingLine[]): string {
  const total = lines.reduce(
    (sum, { rating }) => sum + (rating.kind === 'press' ? 0 : rating.count),
    0,
  )
  const shown =
    total < 10_000 ? total.toLocaleString('fr-FR') : compactCount.format(total)
  return `${shown} vote${total > 1 ? 's' : ''}`
}

/**
 * The scores the votes of a rating are split between, from the lowest to
 * `scale`: whole ones from 1 or from 0, or every half point.
 */
export function voteScores(votes: readonly number[], scale: number) {
  const step = votes.length > scale + 1 ? 0.5 : 1
  return votes.map((_, index) => scale - (votes.length - 1 - index) * step)
}
