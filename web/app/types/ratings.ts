/** Ratings averaged on film pages, by the keys of the API. */
export type RatingKey =
  | 'allocine_press'
  | 'allocine_audience'
  | 'ugc'
  | 'senscritique'
  | 'imdb'
  | 'letterboxd'

export interface MovieRating {
  key: RatingKey
  kind: 'press' | 'audience'
  score: number
  /** Best possible score. */
  scale: number
  /** Votes, or reviews for the press. */
  count: number
  /** The film's page on the site. */
  url: string
  observed_at: string
  /** Score of each press title. */
  reviews?: { outlet: string; score: number }[]
  /**
   * Votes for each score, or their percentages, from the lowest to `scale`.
   * `voteScores` gives the scores.
   */
  votes?: number[]
}

export interface MovieRatingsResponse {
  ratings: MovieRating[]
}

/** The average of a film out of 10, and its place among others: high first. */
export interface MovieScore {
  average: number
  rank: number
}

export interface MovieScoresResponse {
  /** By film page. Films without a score are absent. */
  movies: Record<string, MovieScore>
}

/** The weights of the account, for the lists the API sorts by rating. */
export interface RatingWeightParams {
  ignored?: string
  half?: string
  double?: string
}

/** Films shown beside the account's weights. */
export interface RatingExample {
  slug: string
  title: string
  poster_url: string | null
  ratings: MovieRating[]
}

export interface RatingExamplesResponse {
  movies: RatingExample[]
}

/** How much a rating counts in the average: not at all, half, once or twice. */
export type RatingWeight = 'ignored' | 'half' | 'normal' | 'double'

export type RatingWeights = Record<RatingKey, RatingWeight>

/** The ratings in no list count once. */
export interface AccountRatingWeights {
  username: string
  ignored: RatingKey[]
  half: RatingKey[]
  double: RatingKey[]
}

export interface SaveAccountRatingWeights {
  expected_username: string
  /** Comma-separated keys, each in one list at most. */
  ignored: string
  half: string
  double: string
}
