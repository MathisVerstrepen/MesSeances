package schedule

// spokenOnlyInFrench reports a film TMDB lists with French as its original and
// only spoken language. The original language alone is not enough: TMDB files
// foreign-language co-productions such as Minotaure (in Russian) under French.
func (movie PublicMovieRecord) spokenOnlyInFrench() bool {
	return movie.TMDBID > 0 && movie.OriginalLanguage == "fr" && len(movie.SpokenLanguages) == 1 && movie.SpokenLanguages[0] == "fr"
}

// correctFrenchVersions rewrites the VOSTFR sessions of films spoken only in
// French. Many art-house cinemas file every film shown in its original version
// under "VOST" and keep "VF" for dubbed films, so the label says nothing about
// subtitles. CGR alone tags the subtitles apart: its sessions stay subtitled.
// schedulepg.historyEffectiveLanguageSQL mirrors this rule.
func correctFrenchVersions(data *Dataset) {
	french := map[int64]bool{}
	for _, movie := range data.PublicMovies {
		if movie.spokenOnlyInFrench() {
			french[movie.ID] = true
		}
	}
	for i := range data.Showtimes {
		showing := &data.Showtimes[i]
		if showing.Language != LanguageVOSTFR || !french[showing.Movie.PublicMovieID] {
			continue
		}
		showing.Language = LanguageVF
		if recordProvider(showing.Provider, showing.ID) == ProviderCGR {
			showing.Language = LanguageVFSTF
		}
	}
}
