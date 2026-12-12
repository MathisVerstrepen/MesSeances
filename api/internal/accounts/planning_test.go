package accounts

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

func TestNormalizePlanningBlock(t *testing.T) {
	valid := PlanningBlockInput{Label: "  Travail   bureau ", Start: "09:00", End: "18:30", Weekdays: "1,2,3,4,5"}
	block, err := normalizePlanningBlock(valid)
	if err != nil || block.label != "Travail bureau" || block.start != 540 || block.end != 1110 || block.date != nil || block.weekdayBits != 0b11111 {
		t.Fatalf("%+v %v", block, err)
	}
	if !slices.Equal(planningWeekdays(block.weekdayBits), []int{1, 2, 3, 4, 5}) {
		t.Fatal(planningWeekdays(block.weekdayBits))
	}
	once, err := normalizePlanningBlock(PlanningBlockInput{Start: "00:00", End: "24:00", Date: "2026-12-24"})
	if err != nil || once.label != "" || once.end != 1440 || once.date == nil || *once.date != "2026-12-24" || once.weekdayBits != 0 {
		t.Fatalf("%+v %v", once, err)
	}
	if formatPlanningClock(once.end) != "24:00" || formatPlanningClock(65) != "01:05" {
		t.Fatal("clock format")
	}
	for name, input := range map[string]PlanningBlockInput{
		"end before start":   {Start: "10:00", End: "09:00", Weekdays: "1"},
		"empty span":         {Start: "10:00", End: "10:00", Weekdays: "1"},
		"start at midnight":  {Start: "24:00", End: "24:00", Weekdays: "1"},
		"unpadded clock":     {Start: "9:00", End: "10:00", Weekdays: "1"},
		"bad minutes":        {Start: "09:60", End: "10:00", Weekdays: "1"},
		"no recurrence":      {Start: "09:00", End: "10:00"},
		"both recurrences":   {Start: "09:00", End: "10:00", Date: "2026-12-24", Weekdays: "1"},
		"invalid date":       {Start: "09:00", End: "10:00", Date: "2026-02-30"},
		"distant date":       {Start: "09:00", End: "10:00", Date: "2201-01-01"},
		"weekday zero":       {Start: "09:00", End: "10:00", Weekdays: "0"},
		"weekday eight":      {Start: "09:00", End: "10:00", Weekdays: "8"},
		"duplicate weekday":  {Start: "09:00", End: "10:00", Weekdays: "1,1"},
		"padded weekday":     {Start: "09:00", End: "10:00", Weekdays: "01"},
		"empty weekday item": {Start: "09:00", End: "10:00", Weekdays: "1,"},
		"long label":         {Label: strings.Repeat("é", 61), Start: "09:00", End: "10:00", Weekdays: "1"},
		"control label":      {Label: "a\u0000b", Start: "09:00", End: "10:00", Weekdays: "1"},
		"invalid utf8":       {Label: "\xff", Start: "09:00", End: "10:00", Weekdays: "1"},
	} {
		if _, err := normalizePlanningBlock(input); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := normalizePlanningBlock(PlanningBlockInput{Label: strings.Repeat("é", 60), Start: "09:00", End: "10:00", Weekdays: "7"}); err != nil {
		t.Fatal(err)
	}
}

func TestParsePlanningID(t *testing.T) {
	if id, err := parsePlanningID("42"); err != nil || id != 42 {
		t.Fatal(id, err)
	}
	for _, raw := range []string{"", "0", "-1", "042", "1.5", "x", "9223372036854775808"} {
		if _, err := parsePlanningID(raw); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestApplyPlanningListings(t *testing.T) {
	start := time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC)
	view := PlanningView{Items: []PlanningItemView{
		{ID: "1", TheaterID: "ugc-1", ShowtimeID: "ugc-showing-1", ServiceDate: "2026-12-05", Room: "Salle 1", StartTime: start},
		{ID: "2", TheaterID: "ugc-1", ShowtimeID: "ugc-showing-2", ServiceDate: "2026-12-05"},
		{ID: "3", TheaterID: "ugc-1", ShowtimeID: "ugc-showing-3", ServiceDate: "2026-11-01"},
	}}
	keys := view.PlanningListingKeys()
	if len(keys) != 3 || keys[1] != (schedule.PlanningKey{TheaterID: "ugc-1", ShowtimeID: "ugc-showing-2", ServiceDate: "2026-12-05"}) {
		t.Fatal(keys)
	}
	empty, source := "", "https://www.ugc.fr/film.html?id=1"
	live := schedule.PlanningShowtime{Showtime: schedule.Showtime{ID: "ugc-showing-1", Provider: "ugc", StartTime: start.Add(15 * time.Minute), EndTime: start.Add(2 * time.Hour), Room: "Salle 4", BookingURL: &empty, MovieURL: &source, Movie: schedule.Movie{Title: "Film", Slug: "film"}}}
	view.ApplyPlanningListings(map[schedule.PlanningKey]schedule.PlanningShowtime{keys[0]: live}, map[schedule.PlanningKey]bool{keys[1]: true})
	first, second, third := view.Items[0], view.Items[1], view.Items[2]
	if first.Listed == nil || !*first.Listed || first.Room != "Salle 4" || !first.StartTime.Equal(start.Add(15*time.Minute)) || first.BookingURL != nil || first.MovieTitle != "Film" || first.MovieURL == nil || *first.MovieURL != source {
		t.Fatalf("%+v", first)
	}
	if second.Listed == nil || *second.Listed || third.Listed != nil || second.MovieURL != nil {
		t.Fatalf("%+v %+v", second, third)
	}
}
