package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"messeances/api/internal/accounts"
)

const theaterFollowPath = "/api/v1/account/theater-follows"
const validTheaterFollow = `{"expected_username":"owner","expected_revision":"2","theater_ids":"ugc-1","followed":"false"}`

func TestTheaterFollowStrictInput(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"valid", validTheaterFollow, 503},
		{"show", strings.Replace(validTheaterFollow, `"false"`, `"true"`, 1), 503},
		{"several", strings.Replace(validTheaterFollow, "ugc-1", "ugc-2,ugc-1", 1), 503},
		{"max revision", strings.Replace(validTheaterFollow, `"2"`, `"18014398509481982"`, 1), 503},
		{"missing all", `{}`, 400},
		{"empty ids", strings.Replace(validTheaterFollow, "ugc-1", "", 1), 400},
		{"empty id", strings.Replace(validTheaterFollow, "ugc-1", "ugc-1,", 1), 400},
		{"duplicate id", strings.Replace(validTheaterFollow, "ugc-1", "ugc-1,ugc-1", 1), 400},
		{"invalid id", strings.Replace(validTheaterFollow, "ugc-1", "ugc/1", 1), 400},
		{"oversized id", strings.Replace(validTheaterFollow, "ugc-1", strings.Repeat("a", 129), 1), 400},
		{"empty revision", strings.Replace(validTheaterFollow, `"2"`, `""`, 1), 400},
		{"revision padding", strings.Replace(validTheaterFollow, `"2"`, `"02"`, 1), 400},
		{"revision overflow", strings.Replace(validTheaterFollow, `"2"`, `"18014398509481983"`, 1), 400},
		{"numeric revision", strings.Replace(validTheaterFollow, `"2"`, `2`, 1), 400},
		{"array ids", strings.Replace(validTheaterFollow, `"ugc-1"`, `["ugc-1"]`, 1), 400},
		{"boolean", strings.Replace(validTheaterFollow, `"false"`, `false`, 1), 400},
		{"number", strings.Replace(validTheaterFollow, `"false"`, `0`, 1), 400},
		{"null", strings.Replace(validTheaterFollow, `"false"`, `null`, 1), 400},
		{"array", strings.Replace(validTheaterFollow, `"false"`, `[]`, 1), 400},
		{"object", strings.Replace(validTheaterFollow, `"false"`, `{}`, 1), 400},
		{"boolean casing", strings.Replace(validTheaterFollow, `"false"`, `"False"`, 1), 400},
		{"boolean whitespace", strings.Replace(validTheaterFollow, `"false"`, `"false "`, 1), 400},
		{"missing boolean", strings.Replace(validTheaterFollow, `,"followed":"false"`, "", 1), 400},
		{"missing username", strings.Replace(validTheaterFollow, `"expected_username":"owner",`, "", 1), 400},
		{"missing revision", strings.Replace(validTheaterFollow, `"expected_revision":"2",`, "", 1), 400},
		{"missing ids", strings.Replace(validTheaterFollow, `"theater_ids":"ugc-1",`, "", 1), 400},
		{"single id key", strings.Replace(validTheaterFollow, `"theater_ids"`, `"theater_id"`, 1), 400},
		{"case key", strings.Replace(validTheaterFollow, "followed", "Followed", 1), 400},
		{"duplicate", strings.TrimSuffix(validTheaterFollow, "}") + `,"followed":"true"}`, 400},
		{"escaped duplicate", strings.TrimSuffix(validTheaterFollow, "}") + `,"\u0066ollowed":"true"}`, 400},
		{"extra", strings.TrimSuffix(validTheaterFollow, "}") + `,"extra":"x"}`, 400},
		{"trailing", validTheaterFollow + ` {}`, 400},
		{"invalid utf8", validTheaterFollow + "\xff", 400},
		{"surrogate", strings.Replace(validTheaterFollow, "ugc-1", `\ud800`, 1), 400},
		{"body bound", validTheaterFollow + strings.Repeat(" ", 1<<20), 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, "POST", theaterFollowPath, tc.body))
			if w.Code != tc.status {
				t.Fatalf("status %d want %d", w.Code, tc.status)
			}
			assertAccountHeaders(t, w)
		})
	}
}

func TestTheaterFollowSecurityBoundary(t *testing.T) {
	for _, tc := range []struct {
		header, value string
		duplicate     bool
		status        int
	}{
		{"Origin", "", false, 403}, {"Origin", "https://evil.example", false, 403}, {"Origin", "https://messeances.fr", true, 403},
		{"X-Messeances-CSRF", "", false, 403}, {"X-Messeances-CSRF", "1", true, 403},
		{"Sec-Fetch-Site", "cross-site", false, 403}, {"Sec-Fetch-Site", "same-site", false, 403}, {"Sec-Fetch-Site", "same-origin", true, 403},
		{"Content-Type", "application/x-www-form-urlencoded", false, 400},
	} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
		r := theaterPreferenceRequest(t, "POST", theaterFollowPath, validTheaterFollow)
		if tc.duplicate {
			r.Header.Add(tc.header, tc.value)
		} else {
			r.Header.Set(tc.header, tc.value)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s status %d", tc.header, w.Code)
		}
		assertAccountHeaders(t, w)
	}
	for _, method := range []string{"GET", "POST"} {
		for _, suffix := range []string{"?", "?owner=other", "?limit=20"} {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, method, theaterFollowPath+suffix, validTheaterFollow))
			if w.Code != 400 {
				t.Fatal("follow query accepted")
			}
			assertAccountHeaders(t, w)
		}
		for _, cookie := range []string{"bad", strings.Repeat("A", 43) + "; " + accountCookieName + "=" + strings.Repeat("A", 43)} {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: lifecycleHTTPOptions(t)})
			r := theaterPreferenceRequest(t, method, theaterFollowPath, validTheaterFollow)
			r.Header.Set("Cookie", accountCookieName+"="+cookie)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatal("invalid/duplicate cookie accepted")
			}
			assertAccountHeaders(t, w)
		}
	}
}

func TestTheaterFollowUnavailableRoutes(t *testing.T) {
	for _, options := range []AccountOptions{{}, {Enabled: true}, {Enabled: true, Service: lifecycleHTTPOptions(t).Service, Origin: "http://evil.example"}, lifecycleHTTPOptions(t)} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: options})
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, theaterPreferenceRequest(t, method, theaterFollowPath, validTheaterFollow))
			want := 503
			if method != "GET" && method != "POST" {
				want = 405
			}
			if w.Code != want {
				t.Fatalf("%s status %d want %d", method, w.Code, want)
			}
			assertAccountHeaders(t, w)
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("private route exposed CORS")
			}
		}
	}
}

func TestTheaterFollowLimiter(t *testing.T) {
	h, err := newAccountHTTP(lifecycleHTTPOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	h.theaters.now = func() time.Time { return now }
	for range 120 {
		if ok, _ := h.theaters.allow(unknownClientKey); !ok {
			t.Fatal("write capacity")
		}
	}
	w := httptest.NewRecorder()
	accountBoundary(h.mutation(h.saveTheaterFollows, h.theaters)).ServeHTTP(w, theaterPreferenceRequest(t, "POST", theaterFollowPath, validTheaterFollow))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("follow limiter not shared")
	}
	assertAccountHeaders(t, w)
	w = httptest.NewRecorder()
	accountBoundary(h.mutation(h.saveTheaterPreferences, h.theaters)).ServeHTTP(w, theaterPreferenceRequest(t, "POST", theaterPreferencePath, emptyTheaterSelection))
	if w.Code != 429 {
		t.Fatal("selection uses different write bucket")
	}
	for _, limiter := range []*tokenBucketLimiter{h.login, h.send, h.step, h.activityReads} {
		if ok, _ := limiter.allow(unknownClientKey); !ok {
			t.Fatal("writes depleted unrelated bucket")
		}
	}
	now = now.Add(500 * time.Millisecond)
	if ok, _ := h.theaters.allow(unknownClientKey); !ok {
		t.Fatal("write refill")
	}
}

// A bounded, database-free authorization fixture proves registered routes use
// only account cookies and serialize committed snapshots without integration setup.
// With hidden, ugc-1 is selected (revision 1) with its activity hidden (revision 1).
type followHTTPDatabase struct {
	now     time.Time
	pending bool
	hidden  bool
}

func (db followHTTPDatabase) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return &followHTTPTx{db: db}, nil
}

type followHTTPTx struct {
	pgx.Tx
	db followHTTPDatabase
}

func (*followHTTPTx) Commit(context.Context) error   { return nil }
func (*followHTTPTx) Rollback(context.Context) error { return nil }
func (*followHTTPTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

type followHTTPRow struct {
	values []any
	err    error
}

func (row followHTTPRow) Scan(dst ...any) error {
	if row.err != nil {
		return row.err
	}
	if len(dst) != len(row.values) {
		return errors.New("fixture scan arity")
	}
	for i, value := range row.values {
		d := reflect.ValueOf(dst[i]).Elem()
		if value == nil {
			d.SetZero()
		} else {
			d.Set(reflect.ValueOf(value))
		}
	}
	return nil
}
func (tx *followHTTPTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	now := tx.db.now
	username, hash := "owner", "hash"
	scope := accounts.StateComplete
	verified := &now
	if tx.db.pending {
		verified = nil
		scope = accounts.StatePendingEmail
	}
	switch {
	case strings.HasPrefix(sql, "SELECT account_id"):
		return followHTTPRow{values: []any{int64(1)}}
	case strings.HasPrefix(sql, "SELECT id,email"):
		return followHTTPRow{values: []any{int64(1), "owner@example.com", verified, now.Add(-time.Hour), nil, int64(1), nil, nil, int64(0)}}
	case strings.HasPrefix(sql, "SELECT u.username"):
		return followHTTPRow{values: []any{&username, &hash, false, nil, false, nil}}
	case strings.HasPrefix(sql, "SELECT auth_revision"):
		return followHTTPRow{values: []any{int64(1), now, now.Add(time.Hour), now, scope}}
	case strings.Contains(sql, "LEFT JOIN account_activity_hidden_theaters"):
		if tx.db.hidden {
			return followHTTPRow{values: []any{int64(1), []string{"ugc-1"}, int64(1), []string{"ugc-1"}}}
		}
		return followHTTPRow{values: []any{int64(0), []string{}, int64(0), []string{}}}
	case strings.Contains(sql, "FROM account_activity_preferences"):
		return followHTTPRow{values: []any{false, int64(0)}}
	case sql == "SELECT transaction_timestamp()":
		return followHTTPRow{values: []any{now}}
	default:
		return followHTTPRow{err: errors.New("unexpected fixture query")}
	}
}
func followHTTPOptions(t *testing.T, pending bool) AccountOptions {
	t.Helper()
	return followHTTPStateOptions(t, pending, false)
}

func followHTTPStateOptions(t *testing.T, pending, hidden bool) AccountOptions {
	t.Helper()
	now := time.Date(2026, 10, 3, 12, 0, 0, 123456000, time.UTC)
	s, err := accounts.NewService(accounts.NewPostgresStore(followHTTPDatabase{now: now, pending: pending, hidden: hidden}), accounts.ServiceOptions{Now: func() time.Time { return now }, Hasher: unavailableAccountHasher{}, Origin: "https://messeances.fr", AddressHMACKey: []byte(strings.Repeat("h", 32))})
	if err != nil {
		t.Fatal(err)
	}
	return AccountOptions{Enabled: true, Service: s, Origin: "https://messeances.fr"}
}

func TestTheaterFollowAccountCookieAndSnapshot(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, cookie := range []string{"", "messeances_admin=anything", "internal_account=anything", "other=" + strings.Repeat("A", 43)} {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: followHTTPOptions(t, false)})
			r := theaterPreferenceRequest(t, method, theaterFollowPath, validTheaterFollow)
			r.Header.Set("Cookie", cookie)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatal("nonaccount identity authorized", w.Code)
			}
			assertAccountHeaders(t, w)
		}
		for _, pending := range []bool{false, true} {
			h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: followHTTPStateOptions(t, pending, true)})
			r := theaterPreferenceRequest(t, method, theaterFollowPath, validTheaterFollow)
			r.Header.Set("Cookie", accountCookieName+"="+strings.Repeat("A", 43))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assertAccountHeaders(t, w)
			if pending {
				if w.Code != 403 || !strings.Contains(w.Body.String(), "onboarding_required") {
					t.Fatal("pending authorized")
				}
				continue
			}
			if w.Code != 200 || w.Body.String() != "{\"username\":\"owner\",\"revision\":\"2\",\"theater_ids\":[],\"hidden_theater_ids\":[\"ugc-1\"]}\n" {
				t.Fatal("snapshot serialization", w.Code, w.Body.String())
			}
		}
	}
	// Both mutation fences precede no-op serialization.
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{strings.Replace(validTheaterFollow, "owner", "foreign", 1), 401, "authentication_required"},
		{strings.Replace(validTheaterFollow, `"2"`, `"1"`, 1), 409, "theater_follows_changed"},
		// Only selected cinemas can be shown or hidden.
		{strings.Replace(validTheaterFollow, "ugc-1", "ugc-2", 1), 400, "invalid_input"},
	} {
		h := NewHandlerWithOptions(nil, "https://messeances.fr", HandlerOptions{Accounts: followHTTPStateOptions(t, false, true)})
		r := theaterPreferenceRequest(t, "POST", theaterFollowPath, tc.body)
		r.Header.Set("Cookie", accountCookieName+"="+strings.Repeat("A", 43))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatal("fence contract")
		}
	}
}

func TestTheaterFollowErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err           error
		status        int
		code, message string
	}{
		{accounts.ErrInvalidInput, 400, "invalid_input", "Requête invalide."},
		{accounts.ErrUnauthorized, 401, "authentication_required", "Connectez-vous pour continuer."},
		{accounts.ErrPending, 403, "onboarding_required", "Terminez votre inscription."},
		{accounts.ErrTheaterFollowsChanged, 409, "theater_follows_changed", "Vos cinémas ou leur activité ont changé. Vérifiez leur état avant de recommencer."},
		{&accounts.RateLimitError{RetryAfter: 3}, 429, "rate_limited", "Trop de requêtes. Réessayez plus tard."},
		{accounts.ErrUnavailable, 503, "accounts_unavailable", ""},
		{errors.New("secret SQL details"), 503, "accounts_unavailable", ""},
	} {
		w := httptest.NewRecorder()
		accountBoundary(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { accountError(w, tc.err) })).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", theaterFollowPath, nil))
		var envelope struct {
			Error struct{ Code, Message string }
		}
		if json.Unmarshal(w.Body.Bytes(), &envelope) != nil || w.Code != tc.status || envelope.Error.Code != tc.code || (tc.message != "" && envelope.Error.Message != tc.message) {
			t.Fatal("error mapping", w.Body.String())
		}
		if strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "theater_ids") || strings.Contains(w.Body.String(), "username") {
			t.Fatal("unsafe error")
		}
		assertAccountHeaders(t, w)
		if tc.status == 429 && w.Header().Get("Retry-After") != "3" {
			t.Fatal("retry header")
		}
	}
}
