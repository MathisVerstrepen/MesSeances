package synccontrol

import (
	"context"
	"errors"
	"testing"
	"time"

	"messeances/api/internal/dbtest"
)

func TestSourceOverviewIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := dbtest.Pool(t)
	store := NewPostgresRunStore(pool)
	now := time.Date(2026, 12, 24, 13, 32, 0, 0, time.UTC)

	record := func(target Target, startedAt time.Time, providers map[string]ProviderStatus, state JobState) string {
		t.Helper()
		created, err := store.Create(ctx, Status{Target: target, State: StateRunning, Trigger: TriggerManual, StartedAt: startedAt, From: "2026-12-24", Through: "2026-12-24", Providers: providers})
		if err != nil {
			t.Fatal(err)
		}
		if state != StateRunning {
			finished := startedAt.Add(2 * time.Minute)
			// A run still going stores no journal: set it again once finished.
			created.State, created.FinishedAt, created.Providers = state, &finished, providers
			if err := store.Update(ctx, created); err != nil {
				t.Fatal(err)
			}
		}
		return created.ID
	}
	succeeded := func(showtimes, cinemas int) ProviderStatus {
		return ProviderStatus{State: ProviderSucceeded, Outcome: &ProviderOutcome{Sync: SyncOutcome{Showtimes: showtimes, Cinemas: cinemas}, Enrichment: EnrichmentOutcome{Status: EnrichmentComplete}}, Log: []string{"unused"}}
	}
	failed := func(at time.Time) ProviderStatus {
		return ProviderStatus{State: ProviderFailed, ErrorCode: FailureProviderSync, Log: []string{
			failureLog(at, TargetUGC, StageProviderFetch, logFailure{Operation: operationShowings, Category: categoryUnknown, Cause: errors.New("showtime language is unknown")}),
			"https://user:proxy-password@proxy.example/",
		}}
	}

	if current, err := store.CurrentRun(ctx); err != nil || current.Job != nil || current.LatestRunID != "" {
		t.Fatalf("empty current=%+v err=%v", current, err)
	}

	week := now.Add(-7 * 24 * time.Hour)
	record(TargetPathe, now.Add(-31*24*time.Hour), map[string]ProviderStatus{"pathe": succeeded(1, 1)}, StateSucceeded)
	reference := record(TargetPathe, week, map[string]ProviderStatus{"pathe": succeeded(1000, 78), "ugc": {State: ProviderNotRequested}}, StateSucceeded)
	success := record(TargetPathe, now.Add(-time.Hour), map[string]ProviderStatus{"pathe": succeeded(990, 77)}, StateSucceeded)
	failure := record(TargetUGC, now.Add(-30*time.Minute), map[string]ProviderStatus{"ugc": failed(now.Add(-29 * time.Minute))}, StateFailed)
	record(TargetScare, now.Add(-25*time.Minute), map[string]ProviderStatus{"scare": {State: ProviderSkipped}}, StateSucceeded)
	allStarted, kinepolisStarted, kinepolisFinished := now.Add(-20*time.Minute), now.Add(-15*time.Minute), now.Add(-14*time.Minute)
	kinepolis := succeeded(500, 17)
	kinepolis.StartedAt, kinepolis.FinishedAt = &kinepolisStarted, &kinepolisFinished
	cgr := succeeded(600, 73)
	cgr.Outcome.Sync.GeneratedAt = now.Add(-13 * time.Minute)
	running := record(TargetAll, allStarted, map[string]ProviderStatus{"kinepolis": kinepolis, "cgr": cgr, "scare": {State: ProviderSkipped}, "pathe": {State: ProviderRunning}, "ugc": {State: ProviderPending}}, StateRunning)

	theater := func(provider, id string, observed time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO screening_history_theaters (id,provider,provider_id,slug,name,address,city,postal_code,city_slug,city_name,passes,last_observed_at)
			VALUES ($1||'-'||$2,$1,$2,$1||'-'||$2,$2,'','Aix','','aix','Aix','{}',$3)`, provider, id, observed); err != nil {
			t.Fatal(err)
		}
	}
	for _, provider := range []string{"pathe", "scare"} {
		if _, err := pool.Exec(ctx, `INSERT INTO screening_history_providers (provider,collection_started_at,last_publication_at,last_generation,source_generated_at) VALUES ($1,$2,$3,1,$3)`, provider, week, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	theater("pathe", "present", now.Add(-time.Hour))
	theater("pathe", "cezanne", now.Add(-26*time.Hour))
	theater("pathe", "closed", week.Add(-time.Hour))
	theater("scare", "removed", now.Add(-26*time.Hour))
	theater("scare", "disabled", now.Add(-26*time.Hour))
	theater("scare", "lost", now.Add(-26*time.Hour))
	if _, err := pool.Exec(ctx, `INSERT INTO sync_sources (provider,source_key,enabled,name) VALUES ('scare','disabled',false,'d'),('scare','lost',true,'l')`); err != nil {
		t.Fatal(err)
	}

	current, err := store.CurrentRun(ctx)
	if err != nil || current.Job == nil || current.Job.ID != running || current.LatestRunID == "" || current.LatestRunID == running {
		t.Fatalf("current=%+v err=%v", current, err)
	}

	overviews, err := store.SourceOverviews(ctx, now)
	if err != nil || len(overviews) != len(ProviderTargets()) {
		t.Fatalf("overviews=%d err=%v", len(overviews), err)
	}
	byTarget := map[Target]SourceOverview{}
	for _, overview := range overviews {
		byTarget[overview.Target] = overview
	}
	pathe := byTarget[TargetPathe]
	if pathe.LastRun == nil || pathe.LastRun.ID != success || pathe.LastRun.Log != nil || pathe.Reference == nil || pathe.Reference.ID != reference || len(pathe.Points) != 2 {
		t.Fatalf("pathe=%+v", pathe)
	}
	if len(pathe.MissingCinemas) != 1 || pathe.MissingCinemas[0].Name != "cezanne" || len(pathe.Attention) != 1 || pathe.Attention[0] != AttentionCinemas {
		t.Fatalf("pathe missing=%+v attention=%v", pathe.MissingCinemas, pathe.Attention)
	}
	ugc := byTarget[TargetUGC]
	if ugc.LastRun == nil || ugc.LastRun.ID != failure || ugc.Failures != 1 || ugc.LastRun.Detail != "showtime language is unknown" || ugc.LastSuccess != nil {
		t.Fatalf("ugc=%+v", ugc)
	}
	// Sources already done count while the run of every source goes on.
	if run := byTarget[TargetKinepolis].LastRun; run == nil || run.Target != TargetAll || !run.StartedAt.Equal(kinepolisStarted) || run.FinishedAt == nil || !run.FinishedAt.Equal(kinepolisFinished) {
		t.Fatalf("kinepolis=%+v", run)
	}
	// Runs stored before the bounds existed only tell when the programme was read.
	if run := byTarget[TargetCGR].LastRun; run == nil || !run.StartedAt.Equal(cgr.Outcome.Sync.GeneratedAt) || run.FinishedAt != nil {
		t.Fatalf("cgr=%+v", run)
	}
	if run := byTarget[TargetScare].LastRun; run == nil || run.Target != TargetScare || run.State != ProviderSkipped {
		t.Fatalf("scare=%+v", run)
	}
	missing, err := store.missingCinemas(ctx)
	if err != nil || len(missing[TargetScare]) != 1 || missing[TargetScare][0].Name != "lost" {
		t.Fatalf("scare missing=%+v err=%v", missing[TargetScare], err)
	}

	runs, err := store.SourceRuns(ctx, TargetPathe, now)
	if err != nil || len(runs) != 2 || runs[0].ID != success || runs[0].ReferenceID != reference || runs[1].ReferenceID != "" {
		t.Fatalf("runs=%+v err=%v", runs, err)
	}
	failedRuns, err := store.SourceRuns(ctx, TargetUGC, now)
	if err != nil || len(failedRuns) != 1 || len(failedRuns[0].Log) == 0 {
		t.Fatalf("failed runs=%+v err=%v", failedRuns, err)
	}
	for _, line := range failedRuns[0].Log {
		if line == "https://user:proxy-password@proxy.example/" {
			t.Fatal("raw log line exposed")
		}
	}
	if none, err := store.SourceRuns(ctx, TargetMK2, now); err != nil || none == nil || len(none) != 0 {
		t.Fatalf("none=%+v err=%v", none, err)
	}
	if _, err := store.SourceRuns(ctx, TargetAll, now); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("all=%v", err)
	}
}
