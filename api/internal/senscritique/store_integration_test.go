package senscritique

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
	"messeances/api/internal/enrichment"
)

type fakeResolver struct {
	ids   map[int64]int64
	err   error
	calls int
	films []Film
}

func (f *fakeResolver) Resolve(_ context.Context, films []Film) (map[int64]int64, error) {
	f.calls++
	f.films = films
	return f.ids, f.err
}

func TestSensCritiqueRunIntegration(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	store := &Store{Pool: pool}
	logger := slog.New(slog.DiscardHandler)
	if _, err := pool.Exec(ctx, `INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,fetched_at,refresh_after)
VALUES('tmdb',1,'fr-FR','One','Un',90,now(),now()),('tmdb',2,'fr-FR','Two','Deux',90,now(),now())`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
	source := &fakeResolver{}
	// check runs once at the current time and compares the stored state.
	check := func(step string, calls int, first, second, version int64, next time.Duration) {
		t.Helper()
		runOnce(ctx, store, source, logger, func() time.Time { return now })
		var gotFirst, gotSecond, gotVersion int64
		var gotNext time.Time
		if err := pool.QueryRow(ctx, `SELECT (SELECT COALESCE(senscritique_id,0) FROM movie_metadata_cache WHERE provider_movie_id=1),
(SELECT COALESCE(senscritique_id,0) FROM movie_metadata_cache WHERE provider_movie_id=2),
(SELECT version FROM movie_enrichment_state), next_run_at FROM senscritique_sync_state`).Scan(&gotFirst, &gotSecond, &gotVersion, &gotNext); err != nil {
			t.Fatal(err)
		}
		if source.calls != calls || gotFirst != first || gotSecond != second || gotVersion != version || !gotNext.Equal(now.Add(next)) {
			t.Fatalf("%s: calls=%d ids=%d,%d version=%d next=%s", step, source.calls, gotFirst, gotSecond, gotVersion, gotNext.Sub(now))
		}
	}

	source.ids = map[int64]int64{1: 11, 2: 22, 3: 33}
	check("first run", 1, 11, 22, 1, runPeriod)
	if len(source.films) != 2 {
		t.Fatalf("films=%v", source.films)
	}

	now = now.Add(time.Hour)
	check("not due", 1, 11, 22, 1, runPeriod-time.Hour)

	now = now.Add(runPeriod)
	source.err = errors.New("unavailable")
	check("failure keeps IDs", 2, 11, 22, 1, failurePeriod)

	now = now.Add(failurePeriod)
	source.err = ErrBlocked
	check("refusal waits a week", 3, 11, 22, 1, runPeriod)

	now = now.Add(runPeriod)
	source.err = nil
	check("unchanged IDs publish nothing", 4, 11, 22, 1, runPeriod)

	now = now.Add(runPeriod)
	source.ids = map[int64]int64{1: 12}
	check("changed and withdrawn IDs", 5, 12, 0, 2, runPeriod)

	// TMDB metadata writes keep the ID, which this package owns.
	metadata := enrichment.Metadata{Provider: enrichment.ProviderTMDB, ProviderMovieID: 1, Locale: enrichment.LocaleFrench, ProviderTitle: "One", LocalizedTitle: "Nouveau titre", RuntimeMinutes: 91, FetchedAt: now, RefreshAfter: now.Add(time.Hour)}
	if err := enrichment.NewPostgresStore(pool).RefreshMetadata(ctx, []enrichment.Metadata{metadata}); err != nil {
		t.Fatal(err)
	}
	var kept bool
	if err := pool.QueryRow(ctx, `SELECT senscritique_id=12 AND localized_title='Nouveau titre' FROM movie_metadata_cache WHERE provider_movie_id=1`).Scan(&kept); err != nil || !kept {
		t.Fatalf("metadata refresh kept=%v err=%v", kept, err)
	}

	if claimed, err := store.claim(ctx, now.Add(runPeriod)); err != nil || !claimed {
		t.Fatalf("claimed=%v err=%v", claimed, err)
	}
	if claimed, err := store.claim(ctx, now.Add(runPeriod)); err != nil || claimed {
		t.Fatalf("second replica claimed=%v err=%v", claimed, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE movie_metadata_cache SET senscritique_id=0`); err == nil {
		t.Fatal("zero ID accepted")
	}
}
