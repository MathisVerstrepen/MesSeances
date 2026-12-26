package ratings

import (
	"reflect"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestPublishedRatingsIntegration(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	store := &Store{Pool: pool}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	// Films 1 to 5 are on screen: three recent ones, one of last year and an old one.
	// Film 6, better known than all, is not.
	if _, err := pool.Exec(ctx, `INSERT INTO movie_metadata_cache(provider,provider_movie_id,locale,provider_title,localized_title,runtime_minutes,release_date,fetched_at,refresh_after)
SELECT 'tmdb',n,'fr-FR','Film '||n,'Le film '||n,90,(ARRAY['2026-12-01','2026-12-08','2026-12-15','2025-12-15','1995-09-22','2026-12-01'])[n]::date,now(),now() FROM generate_series(1,6) n;
INSERT INTO schedule_snapshot(singleton,version,schema_version,provider,scope,generated_at,timezone,window_from,window_through) VALUES(true,5,1,'ugc','all_cinemas',now(),'Europe/Paris','2026-12-26','2026-12-27')
ON CONFLICT (singleton) DO UPDATE SET version=5;
INSERT INTO movies(generation_id,provider,provider_id,slug,title,runtime_minutes) SELECT 5,'ugc',n::text,'ugc-film-'||n,'Film '||n,90 FROM generate_series(1,5) n;
INSERT INTO movie_matches(source_provider,source_movie_id,metadata_provider,status,metadata_movie_id,score,normalized_source_title,source_runtime_minutes,evaluated_at,retry_after,updated_at)
SELECT 'ugc',n::text,'tmdb','matched',n,1,'film',90,now(),now(),now() FROM generate_series(1,5) n`); err != nil {
		t.Fatal(err)
	}
	for source, siteID := range map[string]string{"allocine": "281293", "ugc": "17120", "senscritique": "39760710", "imdb": "tt0114369", "letterboxd": "seven"} {
		if _, err := pool.Exec(ctx, `INSERT INTO rating_source_state(source,next_run_at) VALUES($1,now())`, source); err != nil {
			t.Fatal(err)
		}
		for film := range int64(6) {
			if film == 4 && source != "imdb" && source != "senscritique" { // Film 5 has two ratings.
				continue
			}
			// The press moves away from the other ratings, more for film 2, then 3.
			press := []float64{4, 1.5, 2.5, 1, 4, 1}[film]
			result := Result{TMDBID: film + 1, SiteID: siteID, Status: Rated}
			switch source {
			case "allocine":
				result.Ratings = []Rating{{Kind: Audience, Score: 4.1, Scale: 5, Count: 3520}, {Kind: Press, Score: press, Scale: 5, Count: 2, Reviews: []Review{{"Le Monde", 2}, {"Elle", 4.5}}}}
			case "senscritique":
				result.Ratings = []Rating{{Kind: Audience, Score: 8, Scale: 10, Count: 900, Votes: []int{0, 0, 0, 0, 0, 0, 100, 700, 100, 0}}}
			case "imdb":
				result.Ratings = []Rating{{Kind: Audience, Score: 8.1, Scale: 10, Count: 2_000_000}}
			default:
				result.Ratings = []Rating{{Kind: Audience, Score: 4.11, Scale: 5, Count: 1000}}
			}
			if err := store.save(ctx, source, []filmCheck{{Result: result, next: now}}, now); err != nil {
				t.Fatal(err)
			}
		}
	}

	got, err := store.Movie(ctx, 2)
	allocine := "https://www.allocine.fr/film/fichefilm_gen_cfilm=281293.html"
	want := []Published{
		{Key: "allocine_press", Kind: Press, Score: 1.5, Scale: 5, Count: 2, URL: allocine, ObservedAt: now, Reviews: []Review{{"Le Monde", 2}, {"Elle", 4.5}}},
		{Key: "allocine_audience", Kind: Audience, Score: 4.1, Scale: 5, Count: 3520, URL: allocine, ObservedAt: now},
		{Key: "ugc", Kind: Audience, Score: 4.11, Scale: 5, Count: 1000, URL: "https://www.ugc.fr/film.html?id=17120", ObservedAt: now},
		{Key: "senscritique", Kind: Audience, Score: 8, Scale: 10, Count: 900, URL: "https://www.senscritique.com/film/-/39760710", ObservedAt: now, Votes: []int{0, 0, 0, 0, 0, 0, 100, 700, 100, 0}},
		{Key: "imdb", Kind: Audience, Score: 8.1, Scale: 10, Count: 2_000_000, URL: "https://www.imdb.com/title/tt0114369/", ObservedAt: now},
		{Key: "letterboxd", Kind: Audience, Score: 4.11, Scale: 5, Count: 1000, URL: "https://letterboxd.com/film/seven/", ObservedAt: now},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ratings=%+v err=%v", got, err)
	}
	if got, err := store.Movie(ctx, 99); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("unknown film=%v err=%v", got, err)
	}

	index, err := store.Index(ctx, now)
	scores := index.Scores(Weights{Ignored: []string{"ugc", "letterboxd", "allocine_press"}})
	if score, rated := scores(5); err != nil || len(index) != 6 || !rated || score.Average != 8.1 {
		t.Fatalf("films=%d score=%+v rated=%v err=%v", len(index), score, rated, err)
	}
	if score, _ := scores(2); score.Average != 8.1 { // 8.2, 8 and 8.1.
		t.Fatalf("score=%+v", score)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM movie_ratings WHERE tmdb_id=6`); err != nil {
		t.Fatal(err)
	}
	for age, films := range map[time.Duration]int{indexLifetime - time.Second: 6, indexLifetime: 5} {
		if index, err := (&Store{Pool: pool, index: index, indexedAt: now}).Index(ctx, now.Add(age)); err != nil || len(index) != films {
			t.Fatalf("after %s: films=%d err=%v", age, len(index), err)
		}
	}

	examples, err := store.Examples(ctx, now)
	if err != nil || len(examples) != 3 || examples[0].TMDBID != 2 || examples[1].TMDBID != 3 || examples[2].TMDBID != 5 {
		t.Fatalf("examples=%+v err=%v", examples, err)
	}
	if len(examples[0].Ratings) != 6 || examples[0].Ratings[0].Reviews != nil || examples[0].Ratings[3].Votes != nil || len(examples[2].Ratings) != 2 {
		t.Fatalf("example ratings=%+v", examples)
	}
}
