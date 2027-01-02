package dataquality

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/dbtest"
	"messeances/api/internal/webhook"
)

// A Thursday: programmes are complete.
var integrationNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

type integration struct {
	*testing.T
	pool  *pgxpool.Pool
	store *Store
	shown int
}

// newIntegration publishes version 1 with four cinemas. Cinema 1 had 15
// sessions a week and has 2 left, cinema 2 goes on as usual, cinema 3 is
// disabled and cinema 4 belongs to a chain.
func newIntegration(t *testing.T) *integration {
	t.Helper()
	pool := dbtest.Pool(t)
	i := &integration{T: t, pool: pool, store: NewStore(pool)}
	i.exec(`INSERT INTO schedule_snapshot (singleton,version,schema_version,provider,scope,generated_at,timezone,window_from,window_through)
VALUES (true,1,1,'combined','all_cinemas',$1,'Europe/Paris','2026-12-10','2027-01-31')`, integrationNow)
	for _, provider := range []string{"scare", "pathe"} {
		i.exec(`INSERT INTO provider_snapshots (generation_id,provider,schema_version,scope,generated_at,timezone,window_from,window_through)
VALUES (1,$1,1,'all_cinemas',$2,'Europe/Paris','2026-12-10','2027-01-31')`, provider, integrationNow.Add(-time.Hour))
		i.exec(`INSERT INTO movies (generation_id,provider,provider_id,slug,title,runtime_minutes)
SELECT 1,$1::text,n,$1||'-film-'||n,'Film '||n,90 FROM unnest(ARRAY['1','2','3']) n`, provider)
		i.exec(`WITH films AS (INSERT INTO public_movies (title,runtime_minutes,identity_anchor_provider,identity_anchor_source_movie_id)
	SELECT 'Film '||n,90,$1,n FROM unnest(ARRAY['1','2']) n RETURNING id,identity_anchor_source_movie_id AS source_id)
INSERT INTO public_movie_sources (source_provider,source_movie_id,public_movie_id,source_slug,title,runtime_minutes)
	SELECT $1,source_id,id,$1||'-film-'||source_id,'Film '||source_id,90 FROM films
	UNION ALL SELECT $1,'3',id,$1||'-film-3','Film 3',90 FROM films WHERE source_id='1'`, provider)
	}
	i.exec(`INSERT INTO sync_sources (provider,source_key,enabled) VALUES ('scare','1',true),('scare','2',true),('scare','3',false)`)
	for _, cinema := range []string{"scare-1", "scare-2", "scare-3", "pathe-4"} {
		i.cinema(cinema, true)
		i.past(cinema, 60)
	}
	i.upcoming("scare-1", 2)
	i.upcoming("scare-2", 15)
	i.upcoming("pathe-4", 15)
	return i
}

func (i *integration) exec(query string, args ...any) {
	i.Helper()
	if _, err := i.pool.Exec(i.Context(), query, args...); err != nil {
		i.Fatal(err)
	}
}

func (i *integration) cinema(id string, published bool) {
	i.Helper()
	provider, key, _ := strings.Cut(id, "-")
	i.exec(`INSERT INTO screening_history_theaters (id,provider,provider_id,slug,name,address,city,postal_code,city_slug,city_name,passes,last_observed_at)
VALUES ($1,$2,$3,$1,$4,'','Foix','','foix','Foix','{}',$5)`, id, provider, key, "Cinéma "+key, integrationNow.Add(-time.Hour))
	if published {
		i.exec(`INSERT INTO theaters (generation_id,id,provider_id,slug,name,address,city,postal_code,provider) VALUES (1,$1,$2,$1,$3,'','Foix','',$4)`,
			id, key, "Cinéma "+key, provider)
	}
}

// past adds sessions over the last four weeks, all seen until they started.
func (i *integration) past(cinema string, count int) {
	i.Helper()
	for n := range count {
		start := integrationNow.Add(-time.Duration(n+1) * lastFourWeeks / time.Duration(count+1))
		i.history(cinema, start, start.Add(-time.Hour), false)
	}
}

func (i *integration) history(cinema string, start, seen time.Time, withdrawn bool) {
	i.Helper()
	provider, _, _ := strings.Cut(cinema, "-")
	i.shown++
	i.exec(`INSERT INTO screening_history_showtimes (id,provider_showing_id,service_date,theater_id,movie_provider_id,start_time,end_time,language,provider_version,format,room,booking_url,provider,first_part_duration_minutes,first_seen_at,last_seen_at,source_generated_at,last_generation,withdrawn)
VALUES ($1::text||'-showing-'||$2::text,$2,($4::timestamptz AT TIME ZONE 'Europe/Paris')::date,$3,'1',$4,$4,'VF','VF','2D','','',$1,0,$5,$5,$5,1,$6)`,
		provider, fmt.Sprint(i.shown), cinema, start, seen, withdrawn)
}

// upcoming replaces the programme of a cinema with bookable sessions, three a day
// from tomorrow.
func (i *integration) upcoming(cinema string, count int) {
	i.Helper()
	i.exec(`DELETE FROM showtimes WHERE theater_id=$1`, cinema)
	for n := range count {
		i.showing(cinema, time.Date(2026, 12, 11+n/3, 13+n%3*3, 0, 0, 0, time.UTC), "1", "1", "https://cinema.example/")
	}
}

func (i *integration) showing(cinema string, start time.Time, room, film, booking string) {
	i.Helper()
	provider, _, _ := strings.Cut(cinema, "-")
	i.shown++
	date := start.In(paris).Format(time.DateOnly)
	i.exec(`INSERT INTO theater_dates (generation_id,theater_id,service_date) VALUES (1,$1,$2::date) ON CONFLICT DO NOTHING`, cinema, date)
	i.exec(`INSERT INTO showtimes (generation_id,id,provider_showing_id,service_date,theater_id,movie_provider_id,start_time,end_time,language,provider_version,format,room,booking_url,provider)
VALUES (1,$1::text||'-showing-'||$2::text,$2,$3::date,$4,$5,$6,$6,'VF','VF','2D',$7,$8,$1)`,
		provider, fmt.Sprint(i.shown), date, cinema, film, start, room, booking)
}

func (i *integration) evaluate(now time.Time) Result {
	i.Helper()
	result, err := i.store.Evaluate(i.Context(), now)
	if err != nil || !result.Evaluated {
		i.Fatal(result, err)
	}
	return result
}

func (i *integration) overview(now time.Time) Overview {
	i.Helper()
	overview, err := i.store.Overview(i.Context(), now)
	if err != nil {
		i.Fatal(err)
	}
	return overview
}

// open lists the open alerts as "check cinema".
func (i *integration) open(now time.Time) string {
	i.Helper()
	var open []string
	for _, alert := range i.overview(now).Alerts {
		open = append(open, alert.Check+" "+alert.TheaterID)
	}
	return strings.Join(open, ",")
}

func (i *integration) pending(now time.Time) string {
	i.Helper()
	alerts, err := i.store.pendingNotifications(i.Context(), now)
	if err != nil {
		i.Fatal(err)
	}
	var pending []string
	for _, alert := range alerts {
		pending = append(pending, alert.Check+" "+alert.TheaterID)
	}
	return strings.Join(pending, ",")
}

func TestEvaluationWithoutProgrammeIntegration(t *testing.T) {
	store := NewStore(dbtest.Pool(t))
	if result, err := store.Evaluate(t.Context(), integrationNow); err != nil || result.Evaluated {
		t.Fatal(result, err)
	}
	overview, err := store.Overview(t.Context(), integrationNow)
	if err != nil || overview.EvaluatedAt != nil || len(overview.Alerts) != 0 || len(overview.Checks) != 5 {
		t.Fatal(overview, err)
	}
	if p, err := store.progress(t.Context()); err != nil || due(p, integrationNow) {
		t.Fatal(p, err)
	}
}

func TestChecksReadPublishedDataIntegration(t *testing.T) {
	i := newIntegration(t)
	day := func(days, hour int) time.Time { return time.Date(2026, 12, 10+days, hour, 0, 0, 0, time.UTC) }
	// Two identities of one film, then two films, in the same room.
	i.showing("scare-2", day(3, 10), "5", "1", "https://cinema.example/")
	i.showing("scare-2", day(3, 10), "5", "3", "https://cinema.example/")
	i.showing("pathe-4", day(3, 10), "5", "1", "https://cinema.example/")
	i.showing("pathe-4", day(3, 10), "5", "2", "https://cinema.example/")
	// Two films without a room, then a session at 05:00 in Paris.
	i.showing("scare-2", day(4, 10), "", "1", "https://cinema.example/")
	i.showing("scare-2", day(4, 10), "", "2", "https://cinema.example/")
	i.showing("scare-2", day(5, 4), "5", "1", "https://cinema.example/")
	// A cinema its source dropped, one dropped longer ago, and one whose sessions
	// were withdrawn or had left the source before they started.
	i.exec(`INSERT INTO sync_sources (provider,source_key,enabled) VALUES ('scare','5',true),('scare','6',true),('scare','7',true),('scare','8',true)`)
	i.cinema("scare-5", false)
	i.past("scare-5", 60)
	i.cinema("scare-6", false)
	i.past("scare-6", 60)
	i.exec(`UPDATE screening_history_theaters SET last_observed_at=$1 WHERE id='scare-6'`, integrationNow.Add(-lastFourWeeks-time.Hour))
	i.cinema("scare-7", true)
	for n := range 60 {
		start := integrationNow.Add(-time.Duration(n+2) * time.Hour)
		if n%2 == 0 {
			i.history("scare-7", start, start.Add(-time.Hour), true)
		} else {
			i.history("scare-7", start, integrationNow.Add(-lastFourWeeks), false)
		}
	}
	i.upcoming("scare-7", 2)
	i.cinema("scare-8", true)
	for n := range 21 {
		i.showing("scare-8", day(1+n/3, 12+n%3*3), "", "1", "")
	}
	result := i.evaluate(integrationNow)
	want := "emptying scare-5,emptying scare-1,few_showtimes scare-7,double_booked_room pathe-4,night_showtimes scare-2,no_booking_link scare-8"
	got := i.open(integrationNow)
	if len(strings.Split(got, ",")) != 6 || result.Open != 6 || result.Opened != 6 || result.Undetermined != 0 {
		t.Fatal(got, result)
	}
	for _, alert := range strings.Split(want, ",") {
		if !strings.Contains(got, alert) {
			t.Error("missing", alert, "in", got)
		}
	}
	for _, alert := range i.overview(integrationNow).Alerts {
		if alert.Published != (alert.TheaterID != "scare-5") || !alert.Since.Equal(integrationNow) || alert.City != "Foix" {
			t.Error(alert)
		}
		if want, ok := map[string]string{
			"scare-1": "2 séances sur 7 jours, contre 15 par semaine d’habitude",
			"scare-5": "Absent de sa source, contre 15 séances par semaine d’habitude",
			"scare-7": "2 séances sur 7 jours",
		}[alert.TheaterID]; ok && alert.Message != want {
			t.Errorf("%s: %q", alert.TheaterID, alert.Message)
		}
	}
}

func TestAlertLifeIntegration(t *testing.T) {
	i := newIntegration(t)
	if result := i.evaluate(integrationNow); result.Opened != 1 {
		t.Fatal(result)
	}
	first := i.overview(integrationNow).Alerts[0]
	// Still there: same alert, same date, fresh figures.
	i.upcoming("scare-1", 1)
	later := integrationNow.Add(6 * time.Hour)
	if result := i.evaluate(later); result.Opened != 0 || result.Closed != 0 || result.Open != 1 {
		t.Fatal(result)
	}
	if alert := i.overview(later).Alerts[0]; alert.ID != first.ID || !alert.Since.Equal(first.Since) || !strings.HasPrefix(alert.Message, "1 séance ") {
		t.Fatal(alert)
	}
	// An evaluation that started before changes nothing.
	if result, err := i.store.Evaluate(t.Context(), integrationNow.Add(time.Hour)); err != nil || result.Evaluated {
		t.Fatal(result, err)
	}
	// Gone: closed. Back: a new alert.
	i.upcoming("scare-1", 15)
	later = later.Add(time.Hour)
	if result := i.evaluate(later); result.Closed != 1 || i.open(later) != "" {
		t.Fatal(result)
	}
	i.upcoming("scare-1", 2)
	later = later.Add(time.Hour)
	i.evaluate(later)
	if alert := i.overview(later).Alerts[0]; alert.ID == first.ID || !alert.Since.Equal(later) {
		t.Fatal(alert)
	}
	// Disabled source: nothing left to watch.
	i.exec(`UPDATE sync_sources SET enabled=false WHERE source_key='1'`)
	later = later.Add(time.Hour)
	if result := i.evaluate(later); result.Closed != 1 || i.open(later) != "" {
		t.Fatal(result)
	}
	// Closed alerts are deleted after six months.
	i.exec(`UPDATE data_quality_alerts SET closed_at=closed_at-interval '181 days',first_detected_at=first_detected_at-interval '181 days',last_detected_at=last_detected_at-interval '181 days'`)
	i.evaluate(later.Add(time.Hour))
	var left int
	if err := i.pool.QueryRow(t.Context(), `SELECT count(*) FROM data_quality_alerts`).Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}

// The day before a new cinema week, a short programme neither opens nor closes
// an alert.
func TestUndeterminedProgrammeIntegration(t *testing.T) {
	i := newIntegration(t)
	i.evaluate(integrationNow)
	tuesday := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	i.exec(`UPDATE provider_snapshots SET generated_at=$1`, tuesday.Add(-time.Hour))
	i.exec(`DELETE FROM showtimes`)
	result := i.evaluate(tuesday)
	if result.Undetermined == 0 || i.overview(tuesday).Undetermined != result.Undetermined || result.Closed != 0 || i.open(tuesday) == "" {
		t.Fatal(result, i.open(tuesday))
	}
}

func TestDismissalIntegration(t *testing.T) {
	i := newIntegration(t)
	ctx := t.Context()
	i.evaluate(integrationNow)
	alert := i.overview(integrationNow).Alerts[0]
	dismiss := func(id int64, until string, now time.Time) {
		t.Helper()
		if err := i.store.Dismiss(ctx, id, "Fermé pour travaux", until, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := i.store.Dismiss(ctx, alert.ID+1, "x", "", integrationNow); !errors.Is(err, ErrAlertNotFound) {
		t.Fatal(err)
	}
	if err := i.store.Restore(ctx, alert.ID); !errors.Is(err, ErrAlertNotFound) {
		t.Fatal(err)
	}
	dismiss(alert.ID, "2026-12-10", integrationNow)
	overview := i.overview(integrationNow)
	if len(overview.Alerts) != 0 || len(overview.Dismissed) != 1 {
		t.Fatal(overview)
	}
	if d := overview.Dismissed[0]; d.ID != alert.ID || d.Closed || d.Reason != "Fermé pour travaux" || d.Until == nil || *d.Until != "2026-12-10" || !d.DismissedAt.Equal(integrationNow) {
		t.Fatal(d)
	}
	// Restored by hand.
	if err := i.store.Restore(ctx, alert.ID); err != nil || i.open(integrationNow) != "emptying scare-1" {
		t.Fatal(err, i.open(integrationNow))
	}
	// The end date is a full day in Paris, and the alert returns without an
	// evaluation, then with one.
	dismiss(alert.ID, "2026-12-10", integrationNow)
	lastMinute := time.Date(2026, 12, 10, 22, 59, 0, 0, time.UTC)
	if i.open(lastMinute) != "" || i.open(lastMinute.Add(time.Minute)) != "emptying scare-1" {
		t.Fatal(i.open(lastMinute), i.open(lastMinute.Add(time.Minute)))
	}
	later := lastMinute.Add(time.Minute)
	i.evaluate(later)
	if overview := i.overview(later); len(overview.Dismissed) != 0 || len(overview.Alerts) != 1 || overview.Alerts[0].ID != alert.ID {
		t.Fatal(overview)
	}
	// Without an end, it also covers the other check of the same problem, and the
	// alert that comes back within two weeks.
	dismiss(alert.ID, "", later)
	i.upcoming("scare-1", 15)
	later = later.Add(time.Hour)
	i.evaluate(later)
	if overview := i.overview(later); len(overview.Dismissed) != 1 || !overview.Dismissed[0].Closed {
		t.Fatal(overview)
	}
	i.exec(`DELETE FROM screening_history_showtimes WHERE theater_id='scare-1'`)
	i.upcoming("scare-1", 0)
	later = later.Add(time.Hour)
	i.evaluate(later)
	if overview := i.overview(later); len(overview.Alerts) != 0 || len(overview.Dismissed) != 1 || overview.Dismissed[0].Check != "few_showtimes" || overview.Dismissed[0].Closed {
		t.Fatal(overview)
	}
	// Gone for two weeks: forgotten.
	i.exec(`UPDATE sync_sources SET enabled=false WHERE source_key='1'`)
	later = later.Add(time.Hour)
	i.evaluate(later)
	i.exec(`UPDATE data_quality_alerts SET first_detected_at=first_detected_at-interval '15 days',last_detected_at=last_detected_at-interval '15 days'`)
	later = later.Add(time.Hour)
	i.evaluate(later)
	if overview := i.overview(later); len(overview.Dismissed) != 0 {
		t.Fatal(overview)
	}
}

func TestNotificationIntegration(t *testing.T) {
	i := newIntegration(t)
	ctx := t.Context()
	var received []notificationPayload
	status := http.StatusInternalServerError
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload notificationPayload
		if json.Unmarshal(body, &payload) != nil || r.Header.Get("X-Webhook-Signature-V2") == "" {
			t.Error("unexpected notification", string(body))
		}
		received = append(received, payload)
		w.WriteHeader(status)
	}))
	defer server.Close()
	worker := &Worker{Store: i.store, Webhook: webhook.NewPoster(server.URL, strings.Repeat("s", 32)), PageURL: "https://messeances.example/admin/data-quality", Logger: slog.New(slog.DiscardHandler)}

	// The alerts of the first evaluation are never sent.
	i.evaluate(integrationNow)
	now := integrationNow.Add(7 * time.Hour)
	i.evaluate(now)
	if pending := i.pending(now); pending != "" {
		t.Fatal(pending)
	}
	// New ones wait for an evaluation six hours later.
	i.upcoming("scare-2", 2)
	i.upcoming("pathe-4", 2)
	now = now.Add(time.Hour)
	i.evaluate(now)
	if i.open(now) == "emptying scare-1" || i.pending(now) != "" {
		t.Fatal(i.open(now), i.pending(now))
	}
	now = now.Add(6 * time.Hour)
	i.evaluate(now)
	if pending := i.pending(now); pending != "emptying scare-2,emptying pathe-4" {
		t.Fatal(pending)
	}
	// One declared normal meanwhile is not sent.
	for _, alert := range i.overview(now).Alerts {
		if alert.TheaterID == "pathe-4" {
			if err := i.store.Dismiss(ctx, alert.ID, "Travaux", "", now); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A refused message stays pending, an accepted one is sent once.
	if worker.deliver(ctx, now) || i.pending(now) != "emptying scare-2" {
		t.Fatal(i.pending(now))
	}
	status = http.StatusOK
	for range 2 {
		if !worker.deliver(ctx, now) {
			t.Fatal("notification refused")
		}
	}
	if len(received) != 2 {
		t.Fatal(received)
	}
	if last := received[1]; last.EventType != "data_quality.new_alerts" || last.Count != 1 || last.ID == "" ||
		!strings.Contains(last.Message, "Cinéma 2 (Foix) : 2 séances sur 7 jours, contre 15 par semaine d’habitude") || strings.Contains(last.Message, "Cinéma 4") {
		t.Fatal(last)
	}
	// Information alone is never sent.
	i.exec(`UPDATE showtimes SET booking_url=''`)
	i.upcoming("scare-2", 15)
	i.upcoming("pathe-4", 21)
	i.exec(`UPDATE showtimes SET booking_url=''`)
	now = now.Add(time.Hour)
	i.evaluate(now)
	now = now.Add(7 * time.Hour)
	i.evaluate(now)
	if !strings.Contains(i.open(now), "no_booking_link pathe-4") || i.pending(now) != "" {
		t.Fatal(i.open(now), i.pending(now))
	}
}

// Writes of the accounts and publications of the syncs must never wait for an
// evaluation, nor the other way round.
func TestEvaluationWaitsForNoWriterIntegration(t *testing.T) {
	i := newIntegration(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	tx, err := i.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(6211428337968315)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE screening_history_showtimes SET withdrawn=true`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM showtimes`); err != nil {
		t.Fatal(err)
	}
	if result, err := i.store.Evaluate(ctx, integrationNow); err != nil || result.Open != 1 {
		t.Fatal(result, err)
	}
}
