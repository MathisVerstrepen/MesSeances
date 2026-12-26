package synccontrol

import (
	"slices"
	"time"
)

// A source that succeeded is worth a look when its showtimes fall by at least
// ShowtimeDropPercent since the same time a week earlier, and by at least
// ShowtimeDropMargin points more than the median change of the other sources:
// a holiday lowers all of them at once.
const (
	ShowtimeDropPercent = 20
	ShowtimeDropMargin  = 10
)

const (
	// Showtimes follow the cinema week, so a run compares with the one nearest
	// to the same time a week earlier.
	referenceDistance  = 7 * 24 * time.Hour
	referenceTolerance = 12 * time.Hour

	sourceOverviewPeriod = 14 * 24 * time.Hour
	// The points start one day earlier: a curve of 14 days then has a value on
	// its first day too.
	sourcePointsPeriod = sourceOverviewPeriod + 24*time.Hour
)

type SourceAttention string

const (
	AttentionCinemas    SourceAttention = "cinemas"
	AttentionShowtimes  SourceAttention = "showtimes"
	AttentionEnrichment SourceAttention = "enrichment"
)

// SourceRun is the part of one run that concerns one source.
type SourceRun struct {
	ID string `json:"id"`
	// Target is the requested target: the source itself, or TargetAll.
	Target     Target           `json:"target"`
	Trigger    TriggerSource    `json:"trigger"`
	Occurrence *Occurrence      `json:"occurrence,omitempty"`
	State      ProviderState    `json:"state"`
	StartedAt  time.Time        `json:"started_at"`
	FinishedAt *time.Time       `json:"finished_at"`
	ErrorCode  FailureCode      `json:"error_code,omitempty"`
	Detail     string           `json:"error_detail,omitempty"`
	Outcome    *ProviderOutcome `json:"outcome,omitempty"`
	Log        []string         `json:"log,omitempty"`
	// ReferenceID is the run this one compares with, a week earlier.
	ReferenceID string `json:"reference_id,omitempty"`
}

// SourcePoint is one run of the source on its curve.
type SourcePoint struct {
	At time.Time `json:"at"`
	// Showtimes is nil for a failed run.
	Showtimes *int `json:"showtimes"`
}

// MissingCinema was published a week earlier and is absent from the current
// programme of its source.
type MissingCinema struct {
	Name       string    `json:"name"`
	City       string    `json:"city"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// SourceOverview is the state of one source, whatever started its runs.
type SourceOverview struct {
	Target Target `json:"target"`
	// LastRun is the latest finished run; Failures counts the failed ones since
	// the last success.
	LastRun     *SourceRun `json:"last_run"`
	Failures    int        `json:"failures"`
	LastSuccess *SourceRun `json:"last_success"`
	// Reference is the run LastSuccess compares with.
	Reference      *SourceRun        `json:"reference"`
	Attention      []SourceAttention `json:"attention"`
	MissingCinemas []MissingCinema   `json:"missing_cinemas"`
	// MedianDurationSeconds covers the successful runs of the last 14 days.
	MedianDurationSeconds *int64 `json:"median_duration_seconds"`
	// Points covers the last 15 days, oldest first.
	Points []SourcePoint `json:"points"`
}

// buildSourceOverview reads the runs of one source, newest first. Attention
// needs every source: see markAttention.
func buildSourceOverview(target Target, runs []SourceRun, missing []MissingCinema, now time.Time) SourceOverview {
	overview := SourceOverview{Target: target, Attention: []SourceAttention{}, MissingCinemas: []MissingCinema{}, Points: []SourcePoint{}}
	if len(runs) == 0 {
		return overview
	}
	last := withoutLog(runs[0])
	overview.LastRun = &last
	for i := range runs {
		if runs[i].State == ProviderFailed && overview.LastSuccess == nil {
			overview.Failures++
		}
		if runs[i].State == ProviderSucceeded && overview.LastSuccess == nil {
			success := withoutLog(runs[i])
			overview.LastSuccess = &success
			if reference := findReference(runs, success.StartedAt); reference != nil {
				copied := withoutLog(*reference)
				overview.Reference = &copied
			}
		}
	}
	since, pointsSince := now.Add(-sourceOverviewPeriod), now.Add(-sourcePointsPeriod)
	var durations []time.Duration
	for _, run := range slices.Backward(runs) {
		if run.StartedAt.Before(pointsSince) {
			continue
		}
		if run.State == ProviderFailed {
			overview.Points = append(overview.Points, SourcePoint{At: run.StartedAt})
		}
		if run.State != ProviderSucceeded || run.Outcome == nil {
			continue
		}
		showtimes := run.Outcome.Sync.Showtimes
		overview.Points = append(overview.Points, SourcePoint{At: run.StartedAt, Showtimes: &showtimes})
		if run.FinishedAt != nil && !run.StartedAt.Before(since) {
			durations = append(durations, run.FinishedAt.Sub(run.StartedAt))
		}
	}
	if len(durations) != 0 {
		slices.Sort(durations)
		middle := len(durations) / 2
		median := (durations[(len(durations)-1)/2] + durations[middle]) / 2
		seconds := int64(median.Round(time.Second) / time.Second)
		overview.MedianDurationSeconds = &seconds
	}
	if overview.LastSuccess != nil {
		compared := overview.LastSuccess.StartedAt.Add(-referenceDistance)
		if overview.Reference != nil {
			compared = overview.Reference.StartedAt
		}
		for _, cinema := range missing {
			if !cinema.LastSeenAt.Before(compared) {
				overview.MissingCinemas = append(overview.MissingCinemas, cinema)
			}
		}
	}
	return overview
}

func withoutLog(run SourceRun) SourceRun {
	run.Log = nil
	return run
}

// findReference returns the successful run nearest to the same time a week
// before at, or nil.
func findReference(runs []SourceRun, at time.Time) *SourceRun {
	target := at.Add(-referenceDistance)
	var nearest *SourceRun
	best := referenceTolerance
	for i := range runs {
		if runs[i].State != ProviderSucceeded || runs[i].Outcome == nil {
			continue
		}
		if distance := runs[i].StartedAt.Sub(target).Abs(); distance <= best {
			nearest, best = &runs[i], distance
		}
	}
	return nearest
}

// markAttention flags the sources whose last run succeeded with less than a
// week earlier.
func markAttention(overviews []SourceOverview) {
	changes := make([]*float64, len(overviews))
	for i := range overviews {
		changes[i] = showtimesChange(overviews[i])
	}
	for i := range overviews {
		overview := &overviews[i]
		if overview.LastRun == nil || overview.LastRun.State != ProviderSucceeded || overview.LastSuccess == nil || overview.LastSuccess.Outcome == nil {
			continue
		}
		outcome := overview.LastSuccess.Outcome
		if len(overview.MissingCinemas) != 0 || overview.Reference != nil && outcome.Sync.Cinemas < overview.Reference.Outcome.Sync.Cinemas {
			overview.Attention = append(overview.Attention, AttentionCinemas)
		}
		if change := changes[i]; change != nil && *change <= -ShowtimeDropPercent && *change <= medianOfOthers(changes, i)-ShowtimeDropMargin {
			overview.Attention = append(overview.Attention, AttentionShowtimes)
		}
		if outcome.Enrichment.Status == EnrichmentDegraded || outcome.Enrichment.Counts != nil && outcome.Enrichment.Counts.Failed > 0 {
			overview.Attention = append(overview.Attention, AttentionEnrichment)
		}
	}
}

// showtimesChange is a percentage, nil without a comparable run.
func showtimesChange(overview SourceOverview) *float64 {
	if overview.LastSuccess == nil || overview.LastSuccess.Outcome == nil || overview.Reference == nil {
		return nil
	}
	before := overview.Reference.Outcome.Sync.Showtimes
	if before == 0 {
		return nil
	}
	change := float64(overview.LastSuccess.Outcome.Sync.Showtimes-before) / float64(before) * 100
	return &change
}

// medianOfOthers is 0 when no other source has a change.
func medianOfOthers(changes []*float64, self int) float64 {
	others := make([]float64, 0, len(changes))
	for i, change := range changes {
		if i != self && change != nil {
			others = append(others, *change)
		}
	}
	if len(others) == 0 {
		return 0
	}
	slices.Sort(others)
	return (others[(len(others)-1)/2] + others[len(others)/2]) / 2
}
