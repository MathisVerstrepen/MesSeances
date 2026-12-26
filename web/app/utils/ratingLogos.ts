import allocineLogo from '~/assets/imgs/allocine_logo.svg?no-inline'
import imdbLogo from '~/assets/imgs/IMDb_logo.svg?no-inline'
import letterboxdLogo from '~/assets/imgs/letterboxd_logo.svg?no-inline'
import senscritiqueLogo from '~/assets/imgs/senscritique.svg?no-inline'
import ugcLogo from '~/assets/imgs/ugc_logo.svg?no-inline'
import type { RatingKey } from '~/types/ratings'

/** The logo of the site behind each rating. */
export const ratingLogos = {
  allocine_press: allocineLogo,
  allocine_audience: allocineLogo,
  ugc: ugcLogo,
  senscritique: senscritiqueLogo,
  imdb: imdbLogo,
  letterboxd: letterboxdLogo,
} satisfies Record<RatingKey, string>
