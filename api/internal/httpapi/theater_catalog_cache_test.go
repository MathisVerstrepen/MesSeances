package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andybalholm/brotli"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/schedule"
)

type swappableSource struct {
	view atomic.Pointer[schedule.SnapshotView]
}

func (s *swappableSource) Snapshot() *schedule.SnapshotView { return s.view.Load() }

func catalogRequest(t *testing.T, handler http.Handler, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeCatalogBody(t *testing.T, response *httptest.ResponseRecorder) []byte {
	t.Helper()
	body := response.Body.Bytes()
	switch response.Header().Get("Content-Encoding") {
	case "br":
		decoded, err := io.ReadAll(brotli.NewReader(bytes.NewReader(body)))
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	case "gzip":
		reader, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	case "":
		return body
	}
	t.Fatal("unexpected encoding", response.Header().Get("Content-Encoding"))
	return nil
}

func TestFullTheaterCatalogEncodingsAndRevalidation(t *testing.T) {
	handler := testHandler(t)
	reference := performRequest(t, handler, "/api/v1/theaters")
	if reference.Code != http.StatusOK {
		t.Fatal(reference.Code, reference.Body.String())
	}
	identity := reference.Body.Bytes()
	var theaters []publicTheaterCatalogItem
	if json.Unmarshal(identity, &theaters) != nil || len(theaters) == 0 || !bytes.HasSuffix(identity, []byte("]\n")) {
		t.Fatal("catalog body", reference.Body.String())
	}
	tag := strings.Trim(reference.Header().Get("ETag"), `"`)
	if tag == "" || reference.Header().Get("Cache-Control") != "max-age=300" || reference.Header().Get("Content-Encoding") != "" || reference.Header().Get("Content-Length") != strconv.Itoa(len(identity)) {
		t.Fatal("identity headers", reference.Header())
	}
	if !strings.Contains(strings.Join(reference.Header().Values("Vary"), ","), "Accept-Encoding") {
		t.Fatal("missing Vary", reference.Header())
	}

	for _, tc := range []struct{ accept, encoding string }{
		{"gzip, deflate, br, zstd", "br"},
		{"BR;q=0.5", "br"},
		{"gzip, deflate, zstd", "gzip"},
		{"br;q=0, gzip", "gzip"},
		{"br;q=0, gzip;q=0", ""},
		{"zstd, identity", ""},
		{"", ""},
	} {
		response := catalogRequest(t, handler, "/api/v1/theaters", map[string]string{"Accept-Encoding": tc.accept})
		wantTag := `"` + tag + `"`
		if tc.encoding != "" {
			wantTag = `"` + tag + "-" + tc.encoding + `"`
		}
		if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != tc.encoding || response.Header().Get("ETag") != wantTag || response.Header().Get("Content-Length") != strconv.Itoa(response.Body.Len()) {
			t.Fatal(tc.accept, response.Code, response.Header())
		}
		if !bytes.Equal(decodeCatalogBody(t, response), identity) {
			t.Fatal("decoded body differs", tc.accept)
		}
	}

	for _, match := range []string{`"` + tag + `"`, `W/"` + tag + `-br"`, `"other", "` + tag + `-gzip"`, "*"} {
		response := catalogRequest(t, handler, "/api/v1/theaters", map[string]string{"Accept-Encoding": "br", "If-None-Match": match})
		if response.Code != http.StatusNotModified || response.Body.Len() != 0 || response.Header().Get("ETag") != `"`+tag+`-br"` || response.Header().Get("Cache-Control") != "max-age=300" {
			t.Fatal(match, response.Code, response.Header())
		}
	}
	for _, match := range []string{`"other"`, `"` + tag + `x"`} {
		response := catalogRequest(t, handler, "/api/v1/theaters", map[string]string{"If-None-Match": match})
		if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), identity) {
			t.Fatal(match, response.Code)
		}
	}

	head := httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/api/v1/theaters", nil)
	head.Header.Set("Accept-Encoding", "gzip")
	headResponse := httptest.NewRecorder()
	handler.ServeHTTP(headResponse, head)
	if headResponse.Code != http.StatusOK || headResponse.Header().Get("Content-Encoding") != "gzip" || headResponse.Header().Get("ETag") == "" {
		t.Fatal("HEAD", headResponse.Code, headResponse.Header())
	}

	filtered := performRequest(t, handler, "/api/v1/theaters?city=Lille")
	if filtered.Header().Get("Cache-Control") != "no-store" || filtered.Header().Get("ETag") != "" || filtered.Header().Get("Content-Encoding") != "" {
		t.Fatal("filtered catalog must stay uncached", filtered.Header())
	}
}

func TestFullTheaterCatalogFollowsPhotoMetadata(t *testing.T) {
	image := cinemaimage.PublicImage{URL: "/api/v1/theaters/ugc/25/image/1", Width: 20, Height: 10}
	var current map[string]cinemaimage.PublicImage
	var lookupErr error
	calls := 0
	f := &publicTheaterImagesFake{catalog: func(ctx context.Context) (map[string]cinemaimage.PublicImage, error) {
		assertCinemaDeadline(t, ctx, 500*time.Millisecond)
		calls++
		return current, lookupErr
	}}
	handler := testHandlerWithOptions(t, HandlerOptions{PublicTheaterImages: f})
	read := func() (string, []publicTheaterCatalogItem) {
		t.Helper()
		response := performRequest(t, handler, "/api/v1/theaters")
		var theaters []publicTheaterCatalogItem
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &theaters) != nil {
			t.Fatal(response.Code, response.Body.String())
		}
		return response.Header().Get("ETag"), theaters
	}
	imageOf := func(theaters []publicTheaterCatalogItem, id string) *cinemaimage.PublicImage {
		for _, theater := range theaters {
			if theater.ID == id {
				return theater.Image
			}
		}
		t.Fatal("missing theater", id)
		return nil
	}

	plainTag, theaters := read()
	if imageOf(theaters, "ugc-25") != nil {
		t.Fatal("unexpected image")
	}
	current = map[string]cinemaimage.PublicImage{"ugc-25": image}
	withImageTag, theaters := read()
	if withImageTag == plainTag || imageOf(theaters, "ugc-25") == nil || *imageOf(theaters, "ugc-25") != image {
		t.Fatal("photo addition not served", withImageTag, plainTag)
	}
	current = map[string]cinemaimage.PublicImage{"ugc-25": {URL: "/api/v1/theaters/ugc/25/image/2", Width: 20, Height: 10}}
	revisedTag, theaters := read()
	if revisedTag == withImageTag || imageOf(theaters, "ugc-25").URL != "/api/v1/theaters/ugc/25/image/2" {
		t.Fatal("photo revision not served")
	}
	// The framing point changes without a new revision, and an equal one reuses the entry.
	focus, err := cinemaimage.NewFocus(33, 5)
	if err != nil {
		t.Fatal(err)
	}
	focused := cinemaimage.PublicImage{URL: "/api/v1/theaters/ugc/25/image/2", Width: 20, Height: 10, Focus: focus}
	current = map[string]cinemaimage.PublicImage{"ugc-25": focused}
	focusedTag, theaters := read()
	if served := imageOf(theaters, "ugc-25"); focusedTag == revisedTag || served.Focus.X != 33 || served.Focus.Y != 5 {
		t.Fatal("framing point not served", served)
	}
	lookupErr = cinemaimage.ErrStorage
	failedTag, theaters := read()
	if failedTag != plainTag || imageOf(theaters, "ugc-25") != nil {
		t.Fatal("failed lookup must serve the catalog without photos", failedTag, plainTag)
	}
	lookupErr, current = nil, nil
	removedTag, _ := read()
	if removedTag != plainTag || calls != 6 {
		t.Fatal("photo removal", removedTag, plainTag, calls)
	}
}

func TestFullTheaterCatalogFollowsSnapshot(t *testing.T) {
	data := fixtureDataset(t)
	source := &swappableSource{}
	source.view.Store(schedule.NewSnapshotView(data))
	service, err := schedule.NewService(source, schedule.ServiceOptions{Now: func() time.Time { return time.Date(2026, 8, 15, 8, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, "http://localhost:3000")
	first := performRequest(t, handler, "/api/v1/theaters")
	if first.Code != http.StatusOK || catalogRequest(t, handler, "/api/v1/theaters", map[string]string{"If-None-Match": first.Header().Get("ETag")}).Code != http.StatusNotModified {
		t.Fatal("initial catalog", first.Code)
	}
	data.Theaters[0].Name = "Nouveau nom"
	source.view.Store(schedule.NewSnapshotView(data))
	second := catalogRequest(t, handler, "/api/v1/theaters", map[string]string{"If-None-Match": first.Header().Get("ETag")})
	if second.Code != http.StatusOK || second.Header().Get("ETag") == first.Header().Get("ETag") || !strings.Contains(second.Body.String(), "Nouveau nom") {
		t.Fatal("snapshot change not served", second.Code, second.Header())
	}
}

func TestTheaterCatalogCacheBuildsOncePerKey(t *testing.T) {
	var cache TheaterCatalogCache
	first, second := &schedule.SnapshotView{}, &schedule.SnapshotView{}
	builds := 0
	items := func() []publicTheaterCatalogItem {
		builds++
		return []publicTheaterCatalogItem{}
	}
	images := map[string]cinemaimage.PublicImage{"ugc-25": {URL: "/x", Width: 1, Height: 1}}
	steps := []struct {
		view   *schedule.SnapshotView
		images map[string]cinemaimage.PublicImage
		builds int
	}{
		{first, nil, 1},
		{first, map[string]cinemaimage.PublicImage{}, 1},
		{first, images, 2},
		{first, map[string]cinemaimage.PublicImage{"ugc-25": {URL: "/x", Width: 1, Height: 1}}, 2},
		{second, images, 3},
		{second, images, 3},
	}
	for i, step := range steps {
		entry, err := cache.entry(step.view, step.images, items)
		if err != nil || entry == nil || builds != step.builds {
			t.Fatal(i, err, builds)
		}
	}
	// The cached key must not alias the caller's map.
	images["ugc-99"] = cinemaimage.PublicImage{}
	if _, err := cache.entry(second, images, items); err != nil || builds != 4 {
		t.Fatal("aliased images", builds)
	}
	if negotiateCatalogEncoding([]string{"gzip;q=1.0", "br; q=0.001"}) != "br" || negotiateCatalogEncoding([]string{"br;q=bad"}) != "" {
		t.Fatal("negotiation across header values")
	}
}

func TestTheaterCatalogPreparedBeforePublication(t *testing.T) {
	source := &swappableSource{}
	service, err := schedule.NewService(source, schedule.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	view := func(name string) *schedule.SnapshotView {
		data := fixtureDataset(t)
		data.Theaters[0].Name = name
		return schedule.NewSnapshotView(data)
	}
	images, lookupErr := map[string]cinemaimage.PublicImage{"ugc-25": {URL: "/x", Width: 1, Height: 1}}, error(nil)
	controller := &publicTheaterImagesFake{catalog: func(context.Context) (map[string]cinemaimage.PublicImage, error) { return images, lookupErr }}
	cache := &TheaterCatalogCache{}
	handler := NewHandlerWithOptions(service, "", HandlerOptions{PublicTheaterImages: controller, TheaterCatalog: cache})
	prepare := func(next *schedule.SnapshotView) *[2]*theaterCatalogEntry {
		t.Helper()
		if err := cache.Prepare(t.Context(), service, controller, next); err != nil {
			t.Fatal(err)
		}
		return cache.entries.Load()
	}
	// Requests must find the entry: building one would replace the slots.
	served := func(prepared *[2]*theaterCatalogEntry, name string) {
		t.Helper()
		response := performRequest(t, handler, "/api/v1/theaters")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), name) || cache.entries.Load() != prepared {
			t.Fatal(name, response.Code, cache.entries.Load() != prepared)
		}
	}

	first, second := view("Premier nom"), view("Second nom")
	prepared := prepare(first)
	source.view.Store(first)
	served(prepared, "Premier nom")
	prepared = prepare(second)
	served(prepared, "Premier nom")
	source.view.Store(second)
	served(prepared, "Second nom")

	// The same catalog in a newer snapshot keeps its compressed bodies.
	same := view("Second nom")
	encoded := prepared[0]
	prepared = prepare(same)
	if prepared[0] == encoded || &prepared[0].brotli[0] != &encoded.brotli[0] || &prepared[0].gzip[0] != &encoded.gzip[0] || prepared[0].tag != encoded.tag {
		t.Fatal("unchanged catalog compressed again")
	}
	source.view.Store(same)
	served(prepared, "Second nom")

	// Cached entries do not keep replaced schedules in memory.
	runtime.GC()
	if prepared[1].view.Value() != nil || prepared[0].view.Value() != same {
		t.Fatal("replaced schedule still referenced")
	}

	// Without photo metadata, the catalog would be encoded for nothing.
	lookupErr = cinemaimage.ErrStorage
	if err := cache.Prepare(t.Context(), service, controller, first); err == nil || cache.entries.Load() != prepared {
		t.Fatal("prepared without photo metadata", err)
	}
}

func BenchmarkTheaterCatalogEntry(b *testing.B) {
	items := make([]publicTheaterCatalogItem, 1450)
	for i := range items {
		id := strconv.Itoa(i)
		items[i] = publicTheaterCatalogItem{TheaterCatalogItem: schedule.TheaterCatalogItem{ID: "ugc-" + id, Slug: "cinema-" + id, Name: "Cinéma " + id, Address: id + " rue de la République", City: "Ville " + strconv.Itoa(i%700), AvailableDates: []string{"2026-08-15", "2026-08-16", "2026-08-17", "2026-08-18", "2026-08-19", "2026-08-20", "2026-08-21"}}}
	}
	view := &schedule.SnapshotView{}
	encoded, err := buildTheaterCatalogEntry(view, nil, items, nil)
	if err != nil {
		b.Fatal(err)
	}
	for name, previous := range map[string]*theaterCatalogEntry{"Changed": nil, "Unchanged": encoded} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := buildTheaterCatalogEntry(view, nil, items, previous); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
