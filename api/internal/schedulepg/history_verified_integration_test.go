package schedulepg

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

type historyStatementCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

func (c *historyStatementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts[data.SQL]++
	return ctx
}
func (*historyStatementCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (c *historyStatementCounter) take() (integrity, inventory int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	integrity, inventory = c.counts[historyIntegritySQL], c.counts[historyOptionInventorySQL]
	c.counts = map[string]int{}
	return integrity, inventory
}

// The integrity check and the filter options run once per history revision,
// whatever the filters, and again after any publication.
func TestHistoryVerifiedOncePerRevisionIntegration(t *testing.T) {
	counter := &historyStatementCounter{counts: map[string]int{}}
	pool := newHistoryPool(t, counter)
	s := NewStore(pool)
	historyPublish(t, s, testDataset(), kinepolisTestDataset())
	assertReads := func(step string, integrity, inventory int) {
		t.Helper()
		if gotIntegrity, gotInventory := counter.take(); gotIntegrity != integrity || gotInventory != inventory {
			t.Fatalf("%s: integrity=%d inventory=%d want %d/%d", step, gotIntegrity, gotInventory, integrity, inventory)
		}
	}
	counter.take()
	if _, err := s.HistoryOptions(t.Context(), schedule.HistoryOptionsQuery{Kind: "city"}); err != nil {
		t.Fatal(err)
	}
	assertReads("option search", 1, 0)
	first := historyGet(t, s, schedule.StatisticsQuery{Film: "ugc-film-200"})
	assertReads("first statistics", 0, 1)
	second := historyGet(t, s, schedule.StatisticsQuery{City: []string{"lille"}})
	assertReads("other filter", 0, 0)
	if len(first.Options.Theaters) == 0 || !reflect.DeepEqual(first.Options, second.Options) || first.Limits.Options != second.Limits.Options {
		t.Fatalf("options changed between filters: %+v %+v", first.Options, second.Options)
	}
	// A response never aliases the shared inventory.
	name := second.Options.Theaters[0].Name
	first.Options.Theaters[0].Name, first.Options.Languages[0] = "mutated", "mutated"
	if got := historyGet(t, s, schedule.StatisticsQuery{}); got.Options.Theaters[0].Name != name || got.Options.Languages[0] == "mutated" {
		t.Fatal("shared options were modified through a response")
	}
	counter.take()

	theater := second.Options.Theaters[0].ID
	historyExec(t, pool, `UPDATE screening_history_theaters SET name='Renamed' WHERE id=$1`, theater)
	renamed := false
	for _, option := range historyGet(t, s, schedule.StatisticsQuery{}).Options.Theaters {
		renamed = renamed || option.ID == theater && option.Name == "Renamed"
	}
	if !renamed {
		t.Fatal("published revision kept older options")
	}
	assertReads("new revision", 1, 1)

	// A broken association fails every read of its revision, then recovers.
	var a, b, c int64
	if err := pool.QueryRow(t.Context(), `SELECT min(public_movie_id),max(public_movie_id) FROM public_movie_sources`).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT min(id) FROM public_movies WHERE id NOT IN ($1,$2)`, a, b).Scan(&c); err != nil {
		t.Fatal(err)
	}
	historyExec(t, pool, `UPDATE public_movies SET redirect_to_id=$1 WHERE id=$2`, c, b)
	historyExec(t, pool, `UPDATE public_movies SET redirect_to_id=$1 WHERE id=$2`, b, a)
	counter.take()
	for i := range 2 {
		if _, err := s.HistoryStatistics(t.Context(), schedule.StatisticsQuery{}); err == nil {
			t.Fatal("broken association accepted")
		}
		assertReads(fmt.Sprintf("broken read %d", i), 1, 0)
	}
	historyExec(t, pool, `UPDATE public_movies SET redirect_to_id=NULL WHERE id=ANY($1)`, []int64{a, b})
	historyGet(t, s, schedule.StatisticsQuery{})
}

// One film's all-time counters are read by source identity. They must match
// the same film read through the dated counters, with and without filters.
func TestHistoryFilmStatisticsMatchDatedCountersIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	s := NewStore(pool)
	historyPublish(t, s, testDataset(), kinepolisTestDataset())
	var sources []string
	if err := pool.QueryRow(t.Context(), `SELECT array_agg(DISTINCT 'film-'||m.public_movie_id) FROM public_movie_sources m JOIN screening_statistics_memberships h ON (h.provider,h.movie_provider_id)=(m.source_provider,m.source_movie_id)`).Scan(&sources); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, film := range sources {
		for _, query := range []schedule.StatisticsQuery{{}, {City: []string{"lille"}}, {Chain: "ugc", Language: "VF"}, {Format: "2D"}} {
			query.Film = film
			allTime := historyGet(t, s, query)
			query.Date, query.DateTo = "2000-01-01", "2099-12-31"
			dated := historyGet(t, s, query)
			assertHistorySums(t, allTime)
			allTime.Range, allTime.GeneratedAt = dated.Range, dated.GeneratedAt
			if !reflect.DeepEqual(allTime, dated) {
				t.Fatalf("film statistics differ for %+v\nall time=%+v\ndated=%+v", query, allTime, dated)
			}
			if len(query.City) == 0 && query.Chain == "" && query.Format == "" {
				total += allTime.Totals.Showtimes
			}
		}
	}
	if want := historyGet(t, s, schedule.StatisticsQuery{}).Totals.Showtimes; len(sources) < 2 || total != want {
		t.Fatalf("films=%d screenings=%d want=%d", len(sources), total, want)
	}
}
