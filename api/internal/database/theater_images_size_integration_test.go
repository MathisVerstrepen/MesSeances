package database

import (
	"strings"
	"testing"
)

func TestLargerTheaterImagesMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	pool, _ := newMigrationTestPool(t, ctx, "movieflow_larger_theater_images_")
	installMigrationPrefix(t, ctx, pool, 116, "116_withdrawn_history_showtimes.sql")
	const save = "INSERT INTO theater_images(provider,provider_theater_id,image_revision,file_key,width,height,size_bytes) VALUES('ugc',$1,1,$2,$3,$4,$5)"
	key := func(letter string) string { return strings.Repeat(letter, 32) + ".webp" }
	if _, e := pool.Exec(ctx, save, "25", key("a"), 1600, 900, 1048576); e != nil {
		t.Fatal(e)
	}
	if e := RunMigrations(ctx, pool); e != nil {
		t.Fatal(e)
	}
	var width int
	if e := pool.QueryRow(ctx, "SELECT width FROM theater_images WHERE provider_theater_id='25'").Scan(&width); e != nil || width != 1600 {
		t.Fatal("existing photo changed", width, e)
	}
	if _, e := pool.Exec(ctx, save, "26", key("b"), 2720, 2720, 2097152); e != nil {
		t.Fatal("new limits rejected", e)
	}
	for name, values := range map[string][3]int{"width": {2721, 1, 1}, "height": {1, 2721, 1}, "size": {1, 1, 2097153}, "zero": {0, 1, 1}} {
		if _, e := pool.Exec(ctx, save, "27", key("c"), values[0], values[1], values[2]); e == nil {
			t.Fatal("invalid photo accepted", name)
		}
	}
	if _, e := pool.Exec(ctx, "UPDATE theater_images SET width=NULL WHERE provider_theater_id='26'"); e == nil {
		t.Fatal("partial metadata accepted")
	}
}
