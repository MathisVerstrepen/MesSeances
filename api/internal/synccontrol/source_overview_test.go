package synccontrol

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

var overviewNow = time.Date(2026, 12, 24, 13, 32, 0, 0, time.UTC)

func overviewRun(id int, age time.Duration, state ProviderState, showtimes, cinemas int) SourceRun {
	started := overviewNow.Add(-age)
	finished := started.Add(time.Duration(id) * time.Minute)
	run := SourceRun{ID: strconv.Itoa(id), Target: TargetPathe, State: state, StartedAt: started, FinishedAt: &finished}
	if state == ProviderSucceeded {
		run.Outcome = &ProviderOutcome{Sync: SyncOutcome{Showtimes: showtimes, Cinemas: cinemas}, Enrichment: EnrichmentOutcome{Status: EnrichmentComplete}}
	}
	return run
}

const overviewDay = 24 * time.Hour

func TestFindReferencePicksNearestRunAWeekEarlier(t *testing.T) {
	runs := []SourceRun{
		overviewRun(1, time.Hour, ProviderSucceeded, 100, 1),
		overviewRun(2, 7*overviewDay-10*time.Hour, ProviderSucceeded, 100, 1),
		overviewRun(3, 7*overviewDay+time.Hour, ProviderFailed, 0, 0),
		overviewRun(4, 7*overviewDay+5*time.Hour, ProviderSucceeded, 100, 1),
		overviewRun(5, 8*overviewDay, ProviderSucceeded, 100, 1),
	}
	if reference := findReference(runs, runs[0].StartedAt); reference == nil || reference.ID != "4" {
		t.Fatalf("reference=%+v", reference)
	}
	// More than half a day apart, the time of day no longer compares.
	if reference := findReference(runs[4:], runs[0].StartedAt); reference != nil {
		t.Fatalf("distant reference=%+v", reference)
	}
}

func TestBuildSourceOverviewKeepsLastSuccessBehindFailures(t *testing.T) {
	empty := buildSourceOverview(TargetPathe, nil, nil, overviewNow)
	if empty.LastRun != nil || empty.Points == nil || empty.MissingCinemas == nil || empty.Attention == nil {
		t.Fatalf("empty=%+v", empty)
	}

	runs := []SourceRun{
		overviewRun(9, time.Hour, ProviderFailed, 0, 0),
		overviewRun(8, 2*time.Hour, ProviderFailed, 0, 0),
		overviewRun(4, 20*time.Hour, ProviderSucceeded, 1043, 4),
		overviewRun(7, 3*overviewDay, ProviderFailed, 0, 0),
		overviewRun(2, 7*overviewDay+20*time.Hour, ProviderSucceeded, 975, 5),
		overviewRun(1, 20*overviewDay, ProviderSucceeded, 900, 4),
	}
	runs[0].Log = []string{"line"}
	missing := []MissingCinema{
		{Name: "Récent", LastSeenAt: runs[4].StartedAt.Add(time.Minute)},
		{Name: "Ancien", LastSeenAt: runs[4].StartedAt.Add(-time.Minute)},
	}
	overview := buildSourceOverview(TargetPathe, runs, missing, overviewNow)
	if overview.Failures != 2 || overview.LastRun.ID != "9" || overview.LastRun.Log != nil || overview.LastSuccess.ID != "4" || overview.Reference == nil || overview.Reference.ID != "2" {
		t.Fatalf("overview=%+v", overview)
	}
	if len(overview.MissingCinemas) != 1 || overview.MissingCinemas[0].Name != "Récent" {
		t.Fatalf("missing=%+v", overview.MissingCinemas)
	}
	// Oldest first, without the run of 20 days ago; its duration does not count either.
	if len(overview.Points) != 5 || overview.Points[0].Showtimes == nil || *overview.Points[0].Showtimes != 975 || overview.Points[4].Showtimes != nil {
		t.Fatalf("points=%+v", overview.Points)
	}
	if overview.MedianDurationSeconds == nil || *overview.MedianDurationSeconds != 180 {
		t.Fatalf("median=%v", overview.MedianDurationSeconds)
	}
	// A failure is shown as such, never as something to look at.
	overviews := []SourceOverview{overview}
	markAttention(overviews)
	if len(overviews[0].Attention) != 0 {
		t.Fatalf("attention=%v", overviews[0].Attention)
	}
}

func overviewWithChange(change int) SourceOverview {
	return buildSourceOverview(TargetPathe, []SourceRun{
		overviewRun(1, time.Hour, ProviderSucceeded, 1000+10*change, 10),
		overviewRun(1, 7*overviewDay, ProviderSucceeded, 1000, 10),
	}, nil, overviewNow)
}

func TestMarkAttentionComparesShowtimesWithOtherSources(t *testing.T) {
	for _, test := range []struct {
		name    string
		change  int
		others  []int
		flagged bool
	}{
		{name: "alone, at the threshold", change: -20, flagged: true},
		{name: "alone, under the threshold", change: -19},
		{name: "isolated drop", change: -26, others: []int{-4, 1, 10}, flagged: true},
		{name: "general drop", change: -26, others: []int{-24, -20, -17}},
		{name: "ten points worse than a general drop", change: -30, others: []int{-24, -20, -17}, flagged: true},
		{name: "far behind but above the threshold", change: -10, others: []int{30, 40}},
	} {
		overviews := []SourceOverview{overviewWithChange(test.change)}
		for _, other := range test.others {
			overviews = append(overviews, overviewWithChange(other))
		}
		markAttention(overviews)
		if flagged := slices.Contains(overviews[0].Attention, AttentionShowtimes); flagged != test.flagged || len(overviews[0].Attention) > 1 {
			t.Errorf("%s: attention=%v", test.name, overviews[0].Attention)
		}
	}
}

func TestMarkAttentionFlagsLostCinemasAndEnrichment(t *testing.T) {
	flags := func(edit func(*SourceOverview)) []SourceAttention {
		overview := overviewWithChange(0)
		edit(&overview)
		overviews := []SourceOverview{overview}
		markAttention(overviews)
		return overviews[0].Attention
	}
	if got := flags(func(*SourceOverview) {}); len(got) != 0 {
		t.Fatalf("unchanged=%v", got)
	}
	if got := flags(func(o *SourceOverview) { o.LastSuccess.Outcome.Sync.Cinemas = 9 }); !slices.Equal(got, []SourceAttention{AttentionCinemas}) {
		t.Fatalf("fewer cinemas=%v", got)
	}
	// One cinema lost behind two new ones.
	if got := flags(func(o *SourceOverview) {
		o.LastSuccess.Outcome.Sync.Cinemas = 11
		o.MissingCinemas = []MissingCinema{{Name: "Le Cézanne"}}
	}); !slices.Equal(got, []SourceAttention{AttentionCinemas}) {
		t.Fatalf("missing cinema=%v", got)
	}
	if got := flags(func(o *SourceOverview) {
		o.LastSuccess.Outcome.Enrichment = EnrichmentOutcome{Status: EnrichmentDegraded}
	}); !slices.Equal(got, []SourceAttention{AttentionEnrichment}) {
		t.Fatalf("degraded=%v", got)
	}
}
