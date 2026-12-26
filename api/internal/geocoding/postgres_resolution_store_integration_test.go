package geocoding_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/dbtest"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
	"messeances/api/internal/schedulepg"
)

func TestPostgresResolutionStoreIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(databaseURL) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := newResolutionIntegrationPool(t)
	publishResolutionSchedule(t, ctx, pool)

	initial := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	currentHash := geocoding.AddressHash("Rue du cinéma", "59000", "Lille")
	rows := []struct {
		providerID string
		values     string
		arguments  []any
	}{
		{providerID: "1", values: `NULL,NULL,'ign','Rue du cinéma',0.81,$2,'ambiguous',$3,50.63,3.06,'59000','Lille','street'`, arguments: []any{currentHash, initial}},
		{providerID: "2", values: `NULL,NULL,'ign',NULL,NULL,$2,'not_found',$3,NULL,NULL,NULL,NULL,NULL`, arguments: []any{currentHash, initial}},
		{providerID: "3", values: `48.5,2.2,'manual',NULL,NULL,NULL,'manual',$2,NULL,NULL,NULL,NULL,NULL`, arguments: []any{initial}},
		{providerID: "4", values: `50.1,3.1,'ign','2 Rue du cinéma',0.9,$2,'matched',$3,NULL,NULL,NULL,NULL,NULL`, arguments: []any{currentHash, initial}},
		{providerID: "5", values: `NULL,NULL,'ign','Rue du cinéma',0.8,$2,'ambiguous',$3,NULL,NULL,'59000','Lille','street'`, arguments: []any{currentHash, initial}},
		{providerID: "6", values: `NULL,NULL,'ign','Rue du cinéma',0.8,$2,'ambiguous',$3,50.6,3.1,'59000','Lille','street'`, arguments: []any{geocoding.AddressHash("old", "59000", "Lille"), initial}},
		{providerID: "99", values: `NULL,NULL,'ign',NULL,NULL,$2,'not_found',$3,NULL,NULL,NULL,NULL,NULL`, arguments: []any{currentHash, initial}},
	}
	for _, row := range rows {
		query := `INSERT INTO theater_locations (provider,provider_theater_id,latitude,longitude,source,matched_label,match_score,address_hash,status,updated_at,candidate_latitude,candidate_longitude,candidate_postal_code,candidate_city,candidate_type) VALUES ('ugc',$1,` + row.values + `)`
		arguments := append([]any{row.providerID}, row.arguments...)
		if _, err := pool.Exec(ctx, query, arguments...); err != nil {
			t.Fatalf("insert location %s failed: %v", row.providerID, err)
		}
	}

	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	point := geocoding.ManualPosition{Latitude: 1, Longitude: 1, Origin: geocoding.OriginPoint}
	service := geocoding.NewResolutionService(geocoding.NewPostgresResolutionStore(pool), nil, func() time.Time { return now })
	items, err := service.Pending(ctx, 100, 0)
	if err != nil || len(items) != 4 {
		t.Fatalf("pending count=%d items=%+v err=%v", len(items), items, err)
	}
	if items[0].ProviderTheaterID != "1" || !items[0].CanAcceptSuggestion || items[0].Suggestion == nil || items[0].Suggestion.Latitude == nil || *items[0].Suggestion.Latitude != 50.63 {
		t.Fatalf("accept-ready item=%+v", items[0])
	}
	if items[1].ProviderTheaterID != "2" || items[1].Suggestion != nil || items[1].CanAcceptSuggestion || items[2].ProviderTheaterID != "5" || items[2].CanAcceptSuggestion || items[3].ProviderTheaterID != "6" || items[3].CanAcceptSuggestion {
		t.Fatalf("pending ordering/availability=%+v", items)
	}
	page, err := service.Pending(ctx, 2, 1)
	if err != nil || len(page) != 2 || page[0].ProviderTheaterID != "2" || page[1].ProviderTheaterID != "5" {
		t.Fatalf("deterministic page=%+v err=%v", page, err)
	}

	inventory, err := service.Inventory(ctx)
	if err != nil || len(inventory) != 7 {
		t.Fatalf("inventory=%d err=%v", len(inventory), err)
	}
	for index, want := range []struct {
		issue     geocoding.Issue
		published bool
	}{{geocoding.IssueAmbiguous, false}, {geocoding.IssueNotFound, false}, {"", true}, {"", true}, {geocoding.IssueAmbiguous, false}, {geocoding.IssueAddressChanged, false}, {geocoding.IssueNew, false}} {
		item := inventory[index]
		if item.ProviderTheaterID != fmt.Sprint(index+1) || item.Issue != want.issue || item.Published != want.published || item.UpcomingShowtimes != 1 || item.Slug != item.TheaterID {
			t.Fatalf("inventory[%d]=%+v", index, item)
		}
	}

	if _, err := service.AcceptSuggestion(ctx, "ugc", "1", initial); err != nil {
		t.Fatalf("accept stored suggestion failed: %v", err)
	}
	if _, err := service.AcceptSuggestion(ctx, "ugc", "1", initial); !errors.Is(err, geocoding.ErrResolutionConflict) {
		t.Fatalf("stale accept err=%v", err)
	}
	if _, err := service.SetManual(ctx, "ugc", "2", &initial, geocoding.ManualPosition{Latitude: -90, Longitude: 180, Origin: geocoding.OriginPoint}); err != nil {
		t.Fatalf("manual resolution failed: %v", err)
	}
	if _, err := service.SetManual(ctx, "ugc", "2", &initial, point); !errors.Is(err, geocoding.ErrResolutionConflict) {
		t.Fatalf("stale manual err=%v", err)
	}
	for providerID, wantErr := range map[string]error{"5": geocoding.ErrResolutionConflict, "6": geocoding.ErrResolutionConflict} {
		if _, err := service.AcceptSuggestion(ctx, "ugc", providerID, initial); !errors.Is(err, wantErr) {
			t.Fatalf("accept %s err=%v", providerID, err)
		}
	}
	for _, input := range []struct {
		providerID string
		expected   time.Time
	}{{"98", initial}, {"99", initial}} {
		if _, err := service.SetManual(ctx, "ugc", input.providerID, &input.expected, point); !errors.Is(err, geocoding.ErrResolutionNotFound) {
			t.Fatalf("manual refusal id=%s err=%v", input.providerID, err)
		}
	}

	assertResolvedLocation(t, ctx, pool, "1", 50.63, 3.06, now, currentHash, geocoding.OriginIGN)
	assertResolvedLocation(t, ctx, pool, "2", -90, 180, now, currentHash, geocoding.OriginPoint)
	var manualLatitude, manualLongitude float64
	if err := pool.QueryRow(ctx, `SELECT latitude,longitude FROM theater_locations WHERE provider='ugc' AND provider_theater_id='3'`).Scan(&manualLatitude, &manualLongitude); err != nil || manualLatitude != 48.5 || manualLongitude != 2.2 {
		t.Fatalf("existing manual changed latitude=%f longitude=%f err=%v", manualLatitude, manualLongitude, err)
	}
	var version int64
	if err := pool.QueryRow(ctx, "SELECT version FROM theater_location_state WHERE singleton=true").Scan(&version); err != nil || version != 2 {
		t.Fatalf("location version=%d err=%v", version, err)
	}
	assertCorrectionsOfPublishedPositions(t, ctx, pool, service, initial, now, currentHash)
	if _, err := pool.Exec(ctx, "UPDATE theater_location_state SET version=$1 WHERE singleton=true", int64(^uint64(0)>>1)); err != nil {
		t.Fatal("install version overflow fixture failed")
	}
	if _, err := service.SetManual(ctx, "ugc", "5", &initial, point); err == nil || errors.Is(err, geocoding.ErrResolutionConflict) || errors.Is(err, geocoding.ErrResolutionNotFound) {
		t.Fatalf("version overflow err=%v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM theater_locations WHERE provider='ugc' AND provider_theater_id='5'`).Scan(&status); err != nil || status != string(geocoding.StatusAmbiguous) {
		t.Fatalf("overflow changed location status=%q err=%v", status, err)
	}
}

func newResolutionIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return dbtest.Pool(t)
}

func publishResolutionSchedule(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	paris, _ := time.LoadLocation(schedule.Timezone)
	start := time.Date(2026, 8, 26, 12, 0, 0, 0, paris)
	dataset := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderUGC, Scope: schedule.ScopeAll, GeneratedAt: start.UTC(), Timezone: schedule.Timezone, Window: schedule.Window{From: "2026-08-26", Through: "2026-08-26"}}
	for id := 1; id <= 7; id++ {
		providerID := fmt.Sprintf("%d", id)
		theaterID := "ugc-" + providerID
		dataset.Theaters = append(dataset.Theaters, schedule.TheaterRecord{ID: theaterID, ProviderID: providerID, Slug: theaterID, Name: "Cinéma " + providerID, Address: "Rue du cinéma", City: "Lille", PostalCode: "59000", AvailableDates: []string{"2026-08-26"}, AcceptedPasses: []string{"UGC_ILLIMITE"}})
		dataset.Showtimes = append(dataset.Showtimes, schedule.ShowtimeRecord{ID: "ugc-showing-" + providerID, ProviderShowingID: providerID, ServiceDate: "2026-08-26", TheaterID: theaterID, Movie: schedule.MovieRecord{ProviderID: providerID, Slug: "ugc-film-" + providerID, Title: "Film " + providerID, RuntimeMinutes: 90}, StartTime: start.Add(time.Duration(id) * time.Hour), EndTime: start.Add(time.Duration(id)*time.Hour + 90*time.Minute), Language: schedule.LanguageVF, ProviderVersion: "VF", Format: schedule.Format2D, BookingURL: "https://www.ugc.fr/reservationSeances.html?id=" + providerID})
	}
	if _, err := schedulepg.NewStore(pool).Replace(ctx, []schedule.Dataset{dataset}); err != nil {
		t.Fatalf("publish schedule fixture failed: %v", err)
	}
}

func assertResolvedLocation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, providerID string, wantLatitude, wantLongitude float64, wantUpdatedAt time.Time, wantHash string, wantOrigin geocoding.Origin) {
	t.Helper()
	var latitude, longitude float64
	var source, status string
	var label, score, hash, candidateLatitude, candidateLongitude, candidatePostalCode, candidateCity, candidateType any
	var updatedAt time.Time
	var verifiedAt *time.Time
	var origin string
	err := pool.QueryRow(ctx, `SELECT latitude,longitude,source,status,matched_label,match_score,address_hash,updated_at,candidate_latitude,candidate_longitude,candidate_postal_code,candidate_city,candidate_type,manual_origin,verified_at
		FROM theater_locations WHERE provider='ugc' AND provider_theater_id=$1`, providerID).Scan(&latitude, &longitude, &source, &status, &label, &score, &hash, &updatedAt, &candidateLatitude, &candidateLongitude, &candidatePostalCode, &candidateCity, &candidateType, &origin, &verifiedAt)
	if err != nil || latitude != wantLatitude || longitude != wantLongitude || source != geocoding.SourceManual || status != string(geocoding.StatusManual) || label != nil || score != nil || hash != wantHash || origin != string(wantOrigin) || verifiedAt == nil || !verifiedAt.Equal(wantUpdatedAt) || !updatedAt.Equal(wantUpdatedAt) || candidateLatitude != nil || candidateLongitude != nil || candidatePostalCode != nil || candidateCity != nil || candidateType != nil {
		t.Fatalf("resolved id=%s lat=%f long=%f source=%s status=%s metadata=%v/%v/%v candidates=%v/%v/%v/%v/%v updated=%s err=%v", providerID, latitude, longitude, source, status, label, score, hash, candidateLatitude, candidateLongitude, candidatePostalCode, candidateCity, candidateType, updatedAt, err)
	}
}

// The site shows cinemas 3 (manual, address never kept) and 4 (matched); 6 was
// searched at another address and 7 was never searched.
func assertCorrectionsOfPublishedPositions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, service *geocoding.ResolutionService, initial, now time.Time, currentHash string) {
	t.Helper()
	version := func() int64 {
		var value int64
		if err := pool.QueryRow(ctx, "SELECT version FROM theater_location_state WHERE singleton=true").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	position := func(id string) geocoding.TheaterPosition {
		items, err := service.Inventory(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			if item.ProviderTheaterID == id {
				return item
			}
		}
		t.Fatalf("cinema %s missing", id)
		return geocoding.TheaterPosition{}
	}
	before := version()

	// Existing manual positions keep their place and learn their address.
	runner, err := geocoding.NewRunner(geocoding.NewPostgresStore(pool), silentProvider{}, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if needed, err := runner.Needed(ctx, geocoding.RunOptions{}); err != nil || !needed {
		t.Fatalf("needed=%t err=%v", needed, err)
	}
	if item := position("3"); !item.Published || item.Check != nil || item.Location.AddressHash != currentHash || !item.Location.UpdatedAt.Equal(initial) || version() != before {
		t.Fatalf("legacy manual=%+v location=%+v version=%d", item, item.Location, version())
	}
	if _, err := pool.Exec(ctx, "UPDATE theater_locations SET address_hash=$1 WHERE provider='ugc' AND provider_theater_id IN ('3','4')", geocoding.AddressHash("old", "59000", "Lille")); err != nil {
		t.Fatal(err)
	}
	if item := position("3"); !item.Published || item.Check == nil || item.Check.Reason != geocoding.CheckAddressChanged {
		t.Fatalf("moved manual=%+v", item)
	}

	// Confirming a position already on the site does not reload the schedule.
	if _, err := service.Verify(ctx, "ugc", "3", now); !errors.Is(err, geocoding.ErrResolutionConflict) {
		t.Fatalf("stale verify err=%v", err)
	}
	if updated, err := service.Verify(ctx, "ugc", "3", initial); err != nil || !updated.Equal(now) || version() != before {
		t.Fatalf("verify updated=%s version=%d err=%v", updated, version(), err)
	}
	if item := position("3"); item.Check != nil || item.Location.VerifiedAt == nil || *item.Location.Latitude != 48.5 {
		t.Fatalf("verified manual=%+v", item)
	}
	// Confirming a match the site ignores since its address changed publishes it.
	if _, err := service.Verify(ctx, "ugc", "4", initial); err != nil || version() != before+1 {
		t.Fatalf("republish version=%d err=%v", version(), err)
	}
	assertResolvedLocation(t, ctx, pool, "4", 50.1, 3.1, now, currentHash, geocoding.OriginIGN)
	if _, err := service.Verify(ctx, "ugc", "6", initial); !errors.Is(err, geocoding.ErrResolutionNotFound) {
		t.Fatalf("verify without position err=%v", err)
	}

	// A published position can be moved, and a cinema never searched placed.
	moved := geocoding.ManualPosition{Latitude: 50.2, Longitude: 3.2, Origin: geocoding.OriginIGN}
	if _, err := service.SetManual(ctx, "ugc", "3", &now, moved); err != nil {
		t.Fatalf("move manual err=%v", err)
	}
	assertResolvedLocation(t, ctx, pool, "3", 50.2, 3.2, now, currentHash, geocoding.OriginIGN)
	if _, err := service.SetManual(ctx, "ugc", "7", &initial, moved); !errors.Is(err, geocoding.ErrResolutionConflict) {
		t.Fatalf("unexpected row err=%v", err)
	}
	if _, err := service.SetManual(ctx, "ugc", "7", nil, moved); err != nil {
		t.Fatalf("first position err=%v", err)
	}
	if _, err := service.SetManual(ctx, "ugc", "7", nil, moved); !errors.Is(err, geocoding.ErrResolutionConflict) {
		t.Fatalf("second first position err=%v", err)
	}
	assertResolvedLocation(t, ctx, pool, "7", 50.2, 3.2, now, currentHash, geocoding.OriginIGN)
	if version() != before+3 {
		t.Fatalf("version=%d want=%d", version(), before+3)
	}
	for _, statement := range []string{
		"UPDATE theater_locations SET manual_origin='google' WHERE provider_theater_id='3'",
		"UPDATE theater_locations SET manual_origin='ign' WHERE provider_theater_id='6'",
		"UPDATE theater_locations SET verified_at=now() WHERE provider_theater_id='6'",
		"UPDATE theater_locations SET address_hash='bad' WHERE provider_theater_id='3'",
	} {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Fatalf("invalid trace accepted: %s", statement)
		}
	}
}

type silentProvider struct{}

func (silentProvider) Search(context.Context, geocoding.Query) ([]geocoding.Candidate, error) {
	return nil, nil
}
