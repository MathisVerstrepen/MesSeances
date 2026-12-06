package accounts

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func planningTestShowtime(theaterID, showtimeID string, start time.Time) schedule.PlanningShowtime {
	booking, poster, language := "https://www.ugc.fr/reservationSeances.html?id=7", "", "en"
	ads := 20
	end := start.Add(2 * time.Hour)
	return schedule.PlanningShowtime{
		Showtime: schedule.Showtime{
			Provider: "ugc", ID: showtimeID,
			Movie:     schedule.Movie{Slug: "film-a", Title: "Film A", RuntimeMinutes: 100, OriginalLanguage: &language},
			StartTime: start, EndTime: start, EstimatedEndTime: &end, EstimatedEndAdsMinutes: &ads,
			Language: "VOSTFR", Format: "2D", Room: "Salle 3", BookingURL: &booking,
		},
		ServiceDate: start.Format(time.DateOnly),
		Theater:     schedule.PlanningTheater{Provider: "ugc", ID: theaterID, Slug: theaterID, Name: "UGC Lille", City: "Lille", CitySlug: "lille"},
		PosterURL:   &poster,
	}
}

func TestPlanningPersistenceIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "one@example.com", "planning_one")
	two := f.complete(t, "two@example.com", "planning_two")
	start := time.Date(2026, 12, 5, 19, 30, 0, 0, time.UTC)

	view, err := f.service.Planning(ctx, one.Cookie.Token)
	if err != nil || view.Username != "planning_one" || view.Items == nil || len(view.Items) != 0 || view.Blocks == nil || view.MaxItems != MaxPlanningItems || view.MaxBlocks != MaxPlanningBlocks || view.DefaultView != PlanningViewWeek {
		t.Fatalf("empty view %+v: %v", view, err)
	}
	if _, err := f.service.SavePlanningPreferences(ctx, one.Cookie.Token, "planning_one", "month"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("unknown view accepted", err)
	}
	if _, err := f.service.SavePlanningPreferences(ctx, two.Cookie.Token, "planning_one", PlanningViewMonth); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner", err)
	}
	for _, defaultView := range []string{PlanningViewMonth, PlanningViewDay, PlanningViewThreeDays} {
		if view, err = f.service.SavePlanningPreferences(ctx, one.Cookie.Token, "planning_one", defaultView); err != nil || view.DefaultView != defaultView {
			t.Fatalf("save %s: %+v %v", defaultView, view.DefaultView, err)
		}
	}
	if other, err := f.service.Planning(ctx, two.Cookie.Token); err != nil || other.DefaultView != PlanningViewWeek {
		t.Fatal("preference leaked across accounts", other.DefaultView, err)
	}
	if _, err := f.service.AddPlanningItem(ctx, two.Cookie.Token, "planning_one", planningTestShowtime("ugc-1", "ugc-showing-1", start)); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner", err)
	}
	view, err = f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_one", planningTestShowtime("ugc-1", "ugc-showing-1", start))
	if err != nil || len(view.Items) != 1 {
		t.Fatalf("add %+v: %v", view, err)
	}
	item := view.Items[0]
	if item.TheaterName != "UGC Lille" || item.MovieTitle != "Film A" || item.MovieOriginalLanguage == nil || *item.MovieOriginalLanguage != "en" ||
		item.ServiceDate != "2026-12-05" || !item.StartTime.Equal(start) || item.EstimatedEndTime == nil || item.EstimatedEndAdsMinutes == nil ||
		item.BookingURL == nil || item.PosterURL != nil || item.BackdropURL != nil || item.Listed != nil {
		t.Fatalf("stored copy %+v", item)
	}
	// Adding again refreshes the copy under the same identity.
	moved := planningTestShowtime("ugc-1", "ugc-showing-1", start.Add(time.Hour))
	moved.Room = "Salle 9"
	view, err = f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_one", moved)
	if err != nil || len(view.Items) != 1 || view.Items[0].ID != item.ID || view.Items[0].Room != "Salle 9" || !view.Items[0].StartTime.Equal(start.Add(time.Hour)) {
		t.Fatalf("refresh %+v: %v", view, err)
	}
	view, err = f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_one", planningTestShowtime("ugc-2", "ugc-showing-1", start.Add(-time.Hour)))
	if err != nil || len(view.Items) != 2 || view.Items[0].TheaterID != "ugc-2" {
		t.Fatalf("second cinema %+v: %v", view, err)
	}
	if other, err := f.service.Planning(ctx, two.Cookie.Token); err != nil || len(other.Items) != 0 {
		t.Fatal("planning leaked across accounts", err)
	}
	if _, err := f.service.DeletePlanningItem(ctx, two.Cookie.Token, "planning_two", item.ID); !errors.Is(err, ErrPlanningItemNotFound) {
		t.Fatal("foreign delete", err)
	}
	if view, err = f.service.DeletePlanningItem(ctx, one.Cookie.Token, "planning_one", item.ID); err != nil || len(view.Items) != 1 {
		t.Fatal("delete", err)
	}
	if _, err := f.service.DeletePlanningItem(ctx, one.Cookie.Token, "planning_one", item.ID); !errors.Is(err, ErrPlanningItemNotFound) {
		t.Fatal("repeated delete", err)
	}

	view, err = f.service.CreatePlanningBlock(ctx, one.Cookie.Token, "planning_one", PlanningBlockInput{Label: "Travail", Start: "09:00", End: "18:00", Weekdays: "1,2,3,4,5"})
	if err != nil || len(view.Blocks) != 1 || view.Blocks[0].Start != "09:00" || view.Blocks[0].End != "18:00" || view.Blocks[0].Date != nil || !slices.Equal(view.Blocks[0].Weekdays, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("create block %+v: %v", view.Blocks, err)
	}
	block := view.Blocks[0]
	view, err = f.service.UpdatePlanningBlock(ctx, one.Cookie.Token, "planning_one", block.ID, PlanningBlockInput{Start: "20:00", End: "24:00", Date: "2026-12-24"})
	if err != nil || len(view.Blocks) != 1 || view.Blocks[0].ID != block.ID || view.Blocks[0].Label != "" || view.Blocks[0].End != "24:00" ||
		view.Blocks[0].Date == nil || *view.Blocks[0].Date != "2026-12-24" || len(view.Blocks[0].Weekdays) != 0 {
		t.Fatalf("update block %+v: %v", view.Blocks, err)
	}
	if _, err := f.service.UpdatePlanningBlock(ctx, two.Cookie.Token, "planning_two", block.ID, PlanningBlockInput{Start: "20:00", End: "21:00", Weekdays: "1"}); !errors.Is(err, ErrPlanningBlockNotFound) {
		t.Fatal("foreign update", err)
	}
	for i := 1; i < MaxPlanningBlocks; i++ {
		if _, err := f.service.CreatePlanningBlock(ctx, one.Cookie.Token, "planning_one", PlanningBlockInput{Label: fmt.Sprint(i), Start: "08:00", End: "09:00", Weekdays: "7"}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := f.service.CreatePlanningBlock(ctx, one.Cookie.Token, "planning_one", PlanningBlockInput{Start: "08:00", End: "09:00", Weekdays: "7"}); !errors.Is(err, ErrPlanningBlockLimit) {
		t.Fatal("block limit", err)
	}
	if view, err = f.service.DeletePlanningBlock(ctx, one.Cookie.Token, "planning_one", block.ID); err != nil || len(view.Blocks) != MaxPlanningBlocks-1 {
		t.Fatal("delete block", err)
	}

	if _, err := f.pool.Exec(ctx, `DELETE FROM accounts WHERE email='one@example.com'`); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM account_planning_items)+(SELECT count(*) FROM account_planning_blocks)+(SELECT count(*) FROM account_planning_preferences)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("account deletion kept planning rows", rows, err)
	}
}

func TestPlanningItemLimitIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "limit@example.com", "planning_limit")
	start := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	if _, err := f.pool.Exec(ctx, `INSERT INTO account_planning_items(account_id,theater_id,showtime_id,provider,theater_provider,theater_slug,theater_name,city,city_slug,movie_slug,movie_title,movie_runtime_minutes,service_date,start_time,end_time,language,format,room,created_at)
 SELECT a.id,'ugc-1','ugc-showing-'||n,'ugc','ugc','ugc-1','UGC','Lille','lille','film','Film',90,'2026-12-05',$1,$1,'VF','2D','',$1
 FROM accounts a, generate_series(1,$2) n WHERE a.email='limit@example.com'`, start, MaxPlanningItems); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_limit", planningTestShowtime("ugc-1", "ugc-showing-new", start)); !errors.Is(err, ErrPlanningItemLimit) {
		t.Fatal("limit", err)
	}
	// Refreshing a showtime already planned stays possible at the limit.
	if _, err := f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_limit", planningTestShowtime("ugc-1", "ugc-showing-1", start)); err != nil {
		t.Fatal("refresh at limit", err)
	}
	// Past showtimes are history: they no longer count toward the limit.
	past := f.now().Add(-48 * time.Hour)
	if _, err := f.pool.Exec(ctx, `UPDATE account_planning_items SET start_time=$1,end_time=$1 WHERE showtime_id<>'ugc-showing-1'`, past); err != nil {
		t.Fatal(err)
	}
	view, err := f.service.AddPlanningItem(ctx, one.Cookie.Token, "planning_limit", planningTestShowtime("ugc-1", "ugc-showing-new", start))
	if err != nil || len(view.Items) != MaxPlanningItems+1 {
		t.Fatal("past showtimes counted toward the limit", len(view.Items), err)
	}
}
