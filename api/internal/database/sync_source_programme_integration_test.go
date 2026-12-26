package database

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncsource"
)

func TestSyncSourceListIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_source_list_")
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM sync_sources;
INSERT INTO sync_sources (provider,source_key,enabled) VALUES ('scare','1',false),('scare','2',true),('webedia','1',false)`); err != nil {
		t.Fatal(err)
	}
	store := syncsource.NewPostgresStore(pool)
	enabled := func() []string {
		t.Helper()
		sources, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{}
		for _, source := range sources {
			if source.CreatedAt.IsZero() {
				t.Fatalf("%s/%s has no creation date", source.Provider, source.Key)
			}
			if source.Enabled {
				keys = append(keys, string(source.Provider)+"/"+source.Key)
			}
		}
		slices.Sort(keys)
		return keys
	}
	if _, err := store.SetListEnabled(ctx, []syncsource.Ref{{Provider: schedule.ProviderScare, Key: "1"}, {Provider: schedule.ProviderWebedia, Key: "2"}}, true); !errors.Is(err, syncsource.ErrNotFound) {
		t.Fatal("unknown source", err)
	}
	if got := enabled(); !slices.Equal(got, []string{"scare/2"}) {
		t.Fatalf("an unknown source changed %v", got)
	}
	// The same key exists for two providers: only the listed one changes.
	updated, err := store.SetListEnabled(ctx, []syncsource.Ref{{Provider: schedule.ProviderScare, Key: "1"}, {Provider: schedule.ProviderScare, Key: "1"}, {Provider: schedule.ProviderScare, Key: "2"}}, true)
	if err != nil || updated != 1 {
		t.Fatal("enable", updated, err)
	}
	if got := enabled(); !slices.Equal(got, []string{"scare/1", "scare/2"}) {
		t.Fatalf("enabled=%v", got)
	}
}

func TestSyncSourceProgrammeIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_source_programme_")
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := syncsource.NewPostgresStore(pool)
	now, today := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC), "2026-12-24"
	if theaters, err := store.Theaters(ctx, now, today); err != nil || len(theaters) != 0 {
		t.Fatal("no publication", theaters, err)
	}
	if days, err := store.DailyShowtimes(ctx, today); err != nil || len(days.Counts) != 0 {
		t.Fatal("no publication", days, err)
	}
	// Generation 1 is retired: only generation 2 is published.
	if _, err := pool.Exec(ctx, `
INSERT INTO schedule_snapshot (version,schema_version,provider,scope,generated_at,timezone,window_from,window_through) VALUES (2,1,'combined','all_cinemas',$1,'Europe/Paris','2026-12-24','2027-01-31');
`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO theaters (generation_id,id,provider_id,slug,name,address,city,postal_code,provider) VALUES
	(1,'scare-1','1','scare-1','Ancien nom','','Foix','','scare'),
	(2,'scare-1','1','scare-1','Le Rex','1 rue du Rex','Foix','09000','scare'),
	(2,'scare-2','2','scare-2','Le Star','','Pau','','scare'),
	(2,'scare-3','3','scare-3','Neuf','','Pau','','scare');
INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes) VALUES (1,'scare','10','scare-film-10','Film',90),(2,'scare','10','scare-film-10','Film',90);
CREATE TEMP TABLE planned (generation_id bigint,id text,theater_id text,service_date date,start_time timestamptz);
INSERT INTO planned VALUES
	(1,'0','scare-1','2026-12-24','2026-12-24T21:00:00+01'),
	(2,'1','scare-1','2026-12-24','2026-12-24T14:00:00+01'),
	(2,'2','scare-1','2026-12-24','2026-12-24T21:00:00+01'),
	(2,'3','scare-1','2026-12-26','2026-12-26T21:00:00+01'),
	(2,'4','scare-1','2027-01-06','2027-01-06T21:00:00+01'),
	(2,'5','scare-1','2027-01-07','2027-01-07T21:00:00+01'),
	(2,'6','scare-3','2026-12-24','2026-12-24T10:00:00+01');
INSERT INTO theater_dates (generation_id,theater_id,service_date) SELECT DISTINCT generation_id,theater_id,service_date FROM planned;
INSERT INTO showtimes (generation_id,id,provider_showing_id,service_date,theater_id,movie_provider_id,start_time,end_time,language,provider_version,format,room,booking_url,provider)
	SELECT generation_id,'scare-showing-'||id,id,service_date,theater_id,'10',start_time,start_time+interval '90 minutes','VF','VF','2D','1','https://cinema.example/','scare' FROM planned;
INSERT INTO screening_statistics_daily (provider,movie_provider_id,theater_id,language,format,service_date,showtime_count) VALUES
	('scare','10','scare-1','VF','2D','2026-12-23',3),('scare','11','scare-1','VF','2D','2026-12-23',2),
	('scare','10','scare-1','VF','2D','2026-12-10',4),('scare','10','scare-1','VF','2D','2026-12-09',9),
	('scare','10','scare-1','VF','2D','2026-12-24',8),
	('scare','10','scare-2','VF','2D','2026-11-02',1),('scare','10','scare-2','VF','2D','2026-11-20',0)`); err != nil {
		t.Fatal(err)
	}

	theaters, err := store.Theaters(ctx, now, today)
	if err != nil || len(theaters) != 3 {
		t.Fatal(theaters, err)
	}
	date := func(date *time.Time) string {
		if date == nil {
			return ""
		}
		return date.Format(time.DateOnly)
	}
	for i, want := range []struct {
		id, name          string
		upcoming          int
		first, last, past string
	}{
		{"scare-1", "Le Rex", 4, "2026-12-24", "2027-01-07", "2026-12-24"},
		{"scare-2", "Le Star", 0, "", "", "2026-11-02"},
		{"scare-3", "Neuf", 0, "", "", "2026-12-24"},
	} {
		got := theaters[i]
		if got.ID != want.id || got.Name != want.name || got.Provider != schedule.ProviderScare || got.Upcoming != want.upcoming || date(got.FirstDate) != want.first || date(got.LastDate) != want.last || date(got.LastPastDate) != want.past {
			t.Errorf("theater=%+v first=%s last=%s past=%s", got, date(got.FirstDate), date(got.LastDate), date(got.LastPastDate))
		}
	}
	if got := theaters[0]; got.ProviderID != "1" || got.Address != "1 rue du Rex" || got.City != "Foix" || got.PostalCode != "09000" {
		t.Errorf("address=%+v", got)
	}

	days, err := store.DailyShowtimes(ctx, today)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]int, syncsource.PastDays+syncsource.FutureDays)
	want[0], want[13], want[14], want[16], want[27] = 4, 5, 2, 1, 1
	if !slices.Equal(days.Counts["scare-1"], want) || days.Counts["scare-2"] != nil || days.Counts["scare-3"][14] != 1 {
		t.Fatalf("counts=%v", days.Counts)
	}
	if again, err := store.DailyShowtimes(ctx, today); err != nil || again != days {
		t.Fatal("unchanged publication was counted again", err)
	}
	if tomorrow, err := store.DailyShowtimes(ctx, "2026-12-25"); err != nil || tomorrow == days || tomorrow.Counts["scare-1"][13] != 8 {
		t.Fatal("next day", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE screening_statistics_daily SET showtime_count=6 WHERE service_date='2026-12-10'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE screening_statistics_state SET revision=revision+1,applied_revision=revision+1`); err != nil {
		t.Fatal(err)
	}
	if updated, err := store.DailyShowtimes(ctx, today); err != nil || updated.Counts["scare-1"][0] != 6 {
		t.Fatal("new statistics were not counted", err)
	}
}
