package schedulepg

import (
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

// The schedule and the history count the VOSTFR sessions of films spoken only
// in French as VOF, and leave the stored label alone.
func TestFrenchFilmVersionsIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	store := NewStore(pool)
	data := testDataset()
	data.Showtimes = data.Showtimes[:1]
	data.Showtimes[0].Language, data.Showtimes[0].ProviderVersion = schedule.LanguageVOSTFR, "VOSTF"
	historyPublish(t, store, data)
	historyOriginalLanguage(t, pool, data.Showtimes[0].Movie.ProviderID, 4200, "fr", data.GeneratedAt)

	for _, tc := range []struct {
		spoken, want string
	}{{"{}", "VOSTFR"}, {"{ru}", "VOSTFR"}, {"{fr,it}", "VOSTFR"}, {"{fr}", "VOF"}} {
		historyExec(t, pool, `UPDATE movie_metadata_cache SET spoken_languages=$1::text[] WHERE provider_movie_id=4200`, tc.spoken)
		history := historyGet(t, NewStore(pool), schedule.StatisticsQuery{})
		if len(history.Versions) != 1 || history.Versions[0].Value != tc.want || len(history.Options.Languages) != 1 || history.Options.Languages[0] != tc.want {
			t.Fatalf("spoken=%s history versions=%+v options=%v", tc.spoken, history.Versions, history.Options.Languages)
		}
		source, err := NewPostgresSource(t.Context(), store)
		if err != nil {
			t.Fatal(err)
		}
		service, err := NewService(source, ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 7, 0, 0, 0, time.UTC) }})
		if err != nil {
			t.Fatal(err)
		}
		upcoming, err := service.Statistics(t.Context(), schedule.StatisticsQuery{})
		if err != nil || len(upcoming.Versions) != 1 || upcoming.Versions[0].Value != tc.want {
			t.Fatalf("spoken=%s versions=%+v err=%v", tc.spoken, upcoming.Versions, err)
		}
		historyCount(t, pool, `SELECT count(*) FROM showtimes WHERE language='VOSTFR'`, 1)
	}
	for _, invalid := range []string{"{FR}", "{fra}", "{NULL}", "{''}"} {
		if _, err := pool.Exec(t.Context(), `UPDATE movie_metadata_cache SET spoken_languages=$1::text[]`, invalid); err == nil {
			t.Fatalf("stored invalid spoken languages %s", invalid)
		}
	}
}
