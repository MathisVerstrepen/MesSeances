package database

import (
	"slices"
	"testing"
)

func TestSCARENullGenresMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	pool, _ := newMigrationTestPool(t, ctx, "movieflow_scare_null_genres_")
	installMigrationPrefix(t, ctx, pool, 125, "125_veo_postal_codes.sql")
	films := []struct {
		id           string
		stored, want []string
		changed      bool
	}{
		{"1-1", []string{"null"}, []string{}, true},
		{"1-2", []string{"Drame", "null"}, []string{"Drame"}, true},
		{"1-3", []string{"Comédie"}, []string{"Comédie"}, false},
		{"1-4", []string{}, []string{}, false},
	}
	for _, film := range films {
		if _, err := pool.Exec(ctx, `WITH page AS (
    INSERT INTO public_movies(identity_anchor_provider,identity_anchor_source_movie_id,title,runtime_minutes,genres,updated_at)
    VALUES('scare',$1,'Film',90,$2,'2026-11-26') RETURNING id
) INSERT INTO public_movie_sources(source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes,genres)
SELECT 'scare',$1,id,'scare-film-'||$1,'Film',90,$2 FROM page`, film.id, film.stored); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, film := range films {
		var source, page []string
		var changed bool
		if err := pool.QueryRow(ctx, `SELECT source.genres,page.genres,page.updated_at<>'2026-11-26'
FROM public_movie_sources source JOIN public_movies page ON page.id=source.public_movie_id
WHERE source.source_provider='scare' AND source.source_movie_id=$1`, film.id).Scan(&source, &page, &changed); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(source, film.want) || !slices.Equal(page, film.want) || changed != film.changed {
			t.Errorf("film %s: source=%q page=%q changed=%v, want %q changed=%v", film.id, source, page, changed, film.want, film.changed)
		}
	}
}
