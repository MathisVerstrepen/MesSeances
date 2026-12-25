package schedule

import "testing"

func TestFrenchFilmVersions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider Provider
		original string
		spoken   []string
		tmdbID   int64
		stored   Language
		want     Language
	}{
		{"original version of a French film", ProviderMK2, "fr", []string{"fr"}, 42, LanguageVOSTFR, LanguageVF},
		{"tagged subtitles stay", ProviderCGR, "fr", []string{"fr"}, 42, LanguageVOSTFR, LanguageVFSTF},
		{"co-production in Russian", ProviderMK2, "fr", []string{"ru"}, 42, LanguageVOSTFR, LanguageVOSTFR},
		{"bilingual film", ProviderMK2, "fr", []string{"fr", "it"}, 42, LanguageVOSTFR, LanguageVOSTFR},
		{"unknown spoken languages", ProviderMK2, "fr", nil, 42, LanguageVOSTFR, LanguageVOSTFR},
		{"foreign film dubbed on set", ProviderMK2, "it", []string{"fr"}, 42, LanguageVOSTFR, LanguageVOSTFR},
		{"no TMDB film", ProviderMK2, "", []string{"fr"}, 0, LanguageVOSTFR, LanguageVOSTFR},
		{"other versions stay", ProviderMK2, "fr", []string{"fr"}, 42, LanguageVFSTF, LanguageVFSTF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := mk2ValidationDataset()
			movie := &data.PublicMovies[0]
			movie.TMDBID, movie.OriginalLanguage, movie.SpokenLanguages = tc.tmdbID, tc.original, tc.spoken
			record := &data.Showtimes[0]
			record.Provider, record.Language = tc.provider, tc.stored
			view := NewSnapshotView(data)
			if got := view.data.Showtimes[0].Language; got != tc.want {
				t.Fatalf("language=%q want=%q", got, tc.want)
			}
			if data.Showtimes[0].Language != tc.stored {
				t.Fatal("source dataset changed")
			}
		})
	}
}

func TestFrenchFilmVersionFilters(t *testing.T) {
	data := mk2ValidationDataset()
	movie := &data.PublicMovies[0]
	movie.TMDBID, movie.RuntimeMinutes, movie.OriginalLanguage, movie.SpokenLanguages = 42, 100, "fr", []string{"fr"}
	record := &data.Showtimes[0]
	record.Movie.RuntimeMinutes, record.Language, record.ProviderVersion = 100, LanguageVOSTFR, "VOSTFR"
	if err := ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	view := newTestSource(data).Snapshot()
	corrected := view.data.Showtimes[0]
	for language, want := range map[Language]bool{LanguageVOF: true, LanguageOriginal: true, LanguageVF: true, LanguageVOSTFR: false} {
		if got := matchesLanguage(corrected.Language, language, movieOriginalLanguage(view, corrected.Movie)); got != want {
			t.Errorf("filter %s=%v want=%v", language, got, want)
		}
	}
}
