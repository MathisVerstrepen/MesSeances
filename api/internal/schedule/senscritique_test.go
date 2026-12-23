package schedule

import (
	"testing"
	"time"
)

func TestSensCritiqueValidationAndMaterialization(t *testing.T) {
	for _, tc := range []struct {
		id, tmdb int64
		valid    bool
	}{{0, 0, true}, {0, 42, true}, {133869221, 42, true}, {133869221, 0, false}, {-1, 42, false}} {
		movie := PublicMovieRecord{ID: 1, IdentityAnchorProvider: ProviderUGC, IdentityAnchorSourceID: "200", Title: "Film", RuntimeMinutes: 90, TMDBID: tc.tmdb, SensCritiqueID: tc.id, UpdatedAt: time.Now().UTC()}
		if err := validatePublicMovieCatalog(Dataset{PublicMovies: []PublicMovieRecord{movie}}); (err == nil) != tc.valid {
			t.Fatalf("id=%d tmdb=%d err=%v", tc.id, tc.tmdb, err)
		}
		got := materializePublicMovie(movie).SensCritiqueID
		if want := tc.valid && tc.id > 0; (got != nil) != want || want && *got != tc.id {
			t.Fatalf("id=%d tmdb=%d materialized=%v", tc.id, tc.tmdb, got)
		}
	}
}
