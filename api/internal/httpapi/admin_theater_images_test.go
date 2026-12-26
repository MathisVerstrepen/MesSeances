package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/enrichment"
)

type theaterImageFake struct {
	calls    int
	err      error
	revision int64
	bytes    []byte
	media    string
	query    cinemaimage.ListQuery
	focus    cinemaimage.Focus
	width    int
	inexact  bool
}

func (f *theaterImageFake) List(_ context.Context, q cinemaimage.ListQuery) (cinemaimage.Inventory, error) {
	f.calls++
	f.query = q
	return cinemaimage.Inventory{Items: []cinemaimage.Theater{}, Limit: q.Limit, Offset: q.Offset}, f.err
}
func (f *theaterImageFake) Upload(_ context.Context, _ cinemaimage.Identity, read func() (cinemaimage.UploadInput, error)) (cinemaimage.Result, error) {
	f.calls++
	if f.err != nil {
		return cinemaimage.Result{}, f.err
	}
	input, e := read()
	f.revision, f.bytes, f.media, f.focus = input.ExpectedRevision, input.Bytes, input.ContentType, input.Focus
	return cinemaimage.Result{ImageRevision: input.ExpectedRevision + 1}, e
}
func (f *theaterImageFake) SetFocus(_ context.Context, _ cinemaimage.Identity, revision int64, focus cinemaimage.Focus) (cinemaimage.Result, error) {
	f.calls++
	f.revision, f.focus = revision, focus
	return cinemaimage.Result{ImageRevision: revision, Image: &cinemaimage.Image{Focus: focus}}, f.err
}
func (f *theaterImageFake) ReadVariant(_ context.Context, _ cinemaimage.Identity, revision int64, width int) ([]byte, bool, error) {
	f.calls++
	f.revision, f.width = revision, width
	return []byte("RIFF-reduced-WEBP"), !f.inexact, f.err
}
func (f *theaterImageFake) Import(_ context.Context, _ cinemaimage.Identity, revision int64, _ string) (cinemaimage.Result, error) {
	f.calls++
	f.revision = revision
	return cinemaimage.Result{ImageRevision: revision + 1}, f.err
}
func (f *theaterImageFake) Remove(_ context.Context, _ cinemaimage.Identity, revision int64) (cinemaimage.Result, error) {
	f.calls++
	f.revision = revision
	return cinemaimage.Result{ImageRevision: revision + 1}, f.err
}
func (f *theaterImageFake) Read(_ context.Context, _ cinemaimage.Identity, revision int64) ([]byte, error) {
	f.calls++
	f.revision = revision
	return []byte("RIFF-fixture-WEBP"), f.err
}
func cinemaAdminHandler(t *testing.T, f TheaterImageController) http.Handler {
	t.Helper()
	return testHandlerWithAdmin(t, AdminOptions{Password: "password", SessionSecret: "test-secret", Reviews: enrichment.NewReviewService(adminReviewStore{}, adminProvider{}, time.Now), TheaterImages: f})
}

const cinemaTarget = "/api/v1/admin/theaters/ugc/25/image"

type observedBody struct {
	io.Reader
	reads int
}

func (b *observedBody) Read(p []byte) (int, error) { b.reads++; return b.Reader.Read(p) }
func TestAdminTheaterImagesAuthOriginBeforeAnyIO(t *testing.T) {
	f := &theaterImageFake{}
	handler := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, handler, "password")
	for _, tc := range []struct{ method, path string }{{http.MethodPost, cinemaTarget}, {http.MethodPost, cinemaTarget + "/import"}, {http.MethodDelete, cinemaTarget}} {
		for _, origin := range []string{"", "https://evil.example", "http://localhost:3000"} {
			body := &observedBody{Reader: strings.NewReader("not parsed")}
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, body)
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != 401 || body.reads != 0 || f.calls != 0 {
				t.Fatal("unauthorized performed IO", w.Code, body.reads, f.calls)
			}
			if origin == "http://localhost:3000" {
				continue
			}
			req = httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, body)
			req.AddCookie(cookie)
			req.Header.Set("Origin", origin)
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != 403 || body.reads != 0 || f.calls != 0 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("wrong Origin performed IO", w.Code, body.reads, f.calls)
			}
		}
	}
	for _, path := range []string{"/api/v1/admin/theaters", "/api/v1/admin/theaters?q=lille&provider=ugc", "/api/v1/admin/theaters?q=%00&provider=unknown", cinemaTarget + "/1"} {
		if response := adminRequest(handler, http.MethodGet, path, "", "", nil); response.Code != 401 {
			t.Fatal(response.Code)
		}
	}
	if f.calls != 0 {
		t.Fatal("unauthorized inventory performed IO", f.calls)
	}
}
func TestAdminTheaterImagesPaginationAndAvailability(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters", "", "", cookie)
	if w.Code != 200 || f.query != (cinemaimage.ListQuery{Limit: 20}) || strings.TrimSpace(w.Body.String()) != `{"items":[],"limit":20,"offset":0,"total":0,"imports_enabled":false}` {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1", "?offset=+1", "?limit=1&limit=2", "?offset=", "?unknown=1", "?offset=1;limit=2", "?offset=%zz"} {
		if w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters"+query, "", "", cookie); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	h = cinemaAdminHandler(t, nil)
	cookie = loginAdmin(t, h, "password")
	if w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters", "", "", cookie); w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestAdminTheaterImagesListFilters(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	for _, tc := range []struct {
		name, query string
		want        cinemaimage.ListQuery
	}{
		{"search", "q=%20LiLLe%20", cinemaimage.ListQuery{Limit: 20, Search: "LiLLe"}},
		{"provider", "provider=ugc", cinemaimage.ListQuery{Limit: 20, Provider: "ugc"}},
		{"combined", "q=lille&provider=kinepolis&limit=1&offset=20", cinemaimage.ListQuery{Limit: 1, Offset: 20, Search: "lille", Provider: "kinepolis"}},
		{"literal", "q=" + url.QueryEscape(`100%_\ O'Neil`), cinemaimage.ListQuery{Limit: 20, Search: `100%_\ O'Neil`}},
		{"empty", "q=%20%20&provider=%20", cinemaimage.ListQuery{Limit: 20}},
		{"unicode", "q=" + url.QueryEscape(" Cinéma "), cinemaimage.ListQuery{Limit: 20, Search: "Cinéma"}},
		{"max_unicode", "q=" + url.QueryEscape(strings.Repeat("é", 1024)), cinemaimage.ListQuery{Limit: 20, Search: strings.Repeat("é", 1024)}},
		{"trimmed_provider", "provider=%20pathe%20", cinemaimage.ListQuery{Limit: 20, Provider: "pathe"}},
		{"all", "all=true", cinemaimage.ListQuery{All: true}},
		{"all_filtered", "provider=mk2&all=true&q=lyon", cinemaimage.ListQuery{All: true, Provider: "mk2", Search: "lyon"}},
		{"pagination_bounds", "limit=100&offset=0001", cinemaimage.ListQuery{Limit: 100, Offset: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := f.calls
			w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters?"+tc.query, "", "", cookie)
			if w.Code != 200 || f.calls != before+1 || f.query != tc.want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d calls=%d query=%+v", w.Code, f.calls, f.query)
			}
		})
	}
	for _, provider := range []string{"ugc", "kinepolis", "pathe", "cgr", "megarama", "cineville", "mk2", "cinewest", "grandecran", "noecinemas", "cinemovida"} {
		t.Run(provider, func(t *testing.T) {
			w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters?provider="+provider, "", "", cookie)
			if w.Code != 200 || f.query.Provider != provider {
				t.Fatal(w.Code, f.query)
			}
		})
	}
}

func TestAdminTheaterImagesListRejectsInvalidFiltersBeforeIO(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	for _, tc := range []struct{ name, query string }{
		{"duplicate_search", "q=lille&q=paris"}, {"duplicate_empty_search", "q=&q="},
		{"duplicate_provider", "provider=ugc&provider=kinepolis"}, {"duplicate_offset", "offset=1&offset=2"},
		{"unknown", "q=lille&search=lille"}, {"unsupported", "provider=other"}, {"combined_provider", "provider=combined"}, {"provider_case", "provider=UGC"},
		{"oversized", "q=" + strings.Repeat("a", 1025)}, {"oversized_unicode", "q=" + url.QueryEscape(strings.Repeat("é", 1025))},
		{"nul", "q=%00"}, {"newline", "q=%0Alille"}, {"tab", "q=lille%09"}, {"c1_control", "q=%C2%85"},
		{"invalid_utf8", "q=%FF"}, {"truncated_utf8", "q=%C3"}, {"invalid_provider_utf8", "provider=%FF"}, {"provider_control", "provider=ugc%0A"},
		{"malformed_escape", "q=%zz"}, {"semicolon", "q=lille;provider=ugc"},
		{"all_false", "all=false"}, {"all_empty", "all="}, {"all_duplicate", "all=true&all=true"}, {"all_with_limit", "all=true&limit=20"}, {"all_with_offset", "offset=0&all=true"},
		{"overflow", "offset=999999999999999999999999999999999999"}, {"signed_offset", "offset=%2B1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := adminRequest(h, http.MethodGet, "/api/v1/admin/theaters?"+tc.query, "", "", cookie)
			if w.Code != 400 || f.calls != 0 || !strings.Contains(w.Body.String(), `"code":"invalid_request"`) {
				t.Fatal(w.Code, f.calls, w.Body.String())
			}
		})
	}
}
func cinemaMultipart(t *testing.T, fields []string, imageSize int) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	for _, field := range fields {
		switch field {
		case "image":
			h := make(textproto.MIMEHeader)
			h.Set("Content-Disposition", `form-data; name="image"; filename="../../unsafe.png"`)
			h.Set("Content-Type", "image/png")
			p, e := writer.CreatePart(h)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = p.Write(make([]byte, imageSize)); e != nil {
				t.Fatal(e)
			}
		case "expected_revision":
			if writer.WriteField(field, "0") != nil {
				t.Fatal("field")
			}
		default:
			if writer.WriteField(field, "unexpected") != nil {
				t.Fatal("field")
			}
		}
	}
	if writer.Close() != nil {
		t.Fatal("multipart close")
	}
	return b.Bytes(), writer.FormDataContentType()
}
func TestAdminTheaterImagesMultipartStrictAndBounded(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	for _, tc := range []struct {
		name         string
		fields       []string
		size, status int
	}{
		{"revision_first", []string{"expected_revision", "image"}, 10, 200}, {"image_first", []string{"image", "expected_revision"}, 10, 200},
		{"duplicate_image", []string{"image", "expected_revision", "image"}, 10, 400}, {"duplicate_revision", []string{"expected_revision", "image", "expected_revision"}, 10, 400},
		{"extra", []string{"expected_revision", "image", "extra"}, 10, 400}, {"missing_revision", []string{"image"}, 10, 400}, {"missing_image", []string{"expected_revision"}, 10, 400},
		{"too_large", []string{"expected_revision", "image"}, cinemaimage.MaxInput + 1, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, media := cinemaMultipart(t, tc.fields, tc.size)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, cinemaTarget, bytes.NewReader(b))
			req.AddCookie(cookie)
			req.Header.Set("Origin", "http://localhost:3000")
			req.Header.Set("Content-Type", media)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	f.err = cinemaimage.ErrBusy
	body := &observedBody{Reader: strings.NewReader("unread")}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, cinemaTarget, body)
	req.AddCookie(cookie)
	req.Header.Set("Origin", "http://localhost:3000")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 503 || w.Header().Get("Retry-After") != "1" || body.reads != 0 {
		t.Fatal("busy body IO", w.Code, body.reads)
	}
}
func TestAdminTheaterImagesStrictJSONAndRevisionReads(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	for _, body := range []string{`{}`, `{"expected_revision":null}`, `{"expected_revision":-1}`, `{"expected_revision":9007199254740992}`, `{"expected_revision":1.1}`, `{"expected_revision":"0"}`, `{"expected_revision":0,"extra":1}`, `{"expected_revision":0,"expected_revision":0}`, `{"Expected_Revision":0}`, `{"expected_revision":0} {}`, `null`, strings.Repeat("x", 4097)} {
		w := adminRequest(h, http.MethodDelete, cinemaTarget, body, "http://localhost:3000", cookie)
		if w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	for _, body := range []string{`{"expected_revision":0}`, `{"expected_revision":0,"url":null}`, `{"expected_revision":0,"url":1}`, `{"expected_revision":0,"url":"x","extra":0}`} {
		w := adminRequest(h, http.MethodPost, cinemaTarget+"/import", body, "http://localhost:3000", cookie)
		if w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	for _, revision := range []string{"0", "01", "-1", "9007199254740992", "x"} {
		w := adminRequest(h, http.MethodGet, cinemaTarget+"/"+revision, "", "", cookie)
		if w.Code != 404 {
			t.Fatal(revision, w.Code)
		}
	}
	w := adminRequest(h, http.MethodGet, cinemaTarget+"/1", "", "", cookie)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Header().Get("Cache-Control") != "private, max-age=2592000, immutable" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Content-Disposition") != `inline; filename="cinema.webp"` || w.Header().Get("Content-Length") == "" || w.Header().Get("ETag") != "" {
		t.Fatal(w.Code, w.Header())
	}
	if w := adminRequest(h, http.MethodGet, "/cinema-images/unsafe.webp", "", "", cookie); w.Code != 404 {
		t.Fatal("public media mount exists", w.Code)
	}
}

func TestAdminTheaterImageReducedCopy(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	if w := adminRequest(h, http.MethodGet, cinemaTarget+"/3/800", "", "", nil); w.Code != 401 || f.calls != 0 {
		t.Fatal("unauthorized read", w.Code, f.calls)
	}
	w := adminRequest(h, http.MethodGet, cinemaTarget+"/3/800", "", "", cookie)
	if w.Code != 200 || f.revision != 3 || f.width != 800 || w.Body.String() != "RIFF-reduced-WEBP" || w.Header().Get("Cache-Control") != "private, max-age=2592000, immutable" {
		t.Fatal(w.Code, f, w.Header())
	}
	f.inexact = true
	if w = adminRequest(h, http.MethodGet, cinemaTarget+"/3/1600", "", "", cookie); w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("stand-in copy must not be cached", w.Code, w.Header())
	}
	calls := f.calls
	for _, width := range []string{"0", "801", "0800", "x"} {
		if w = adminRequest(h, http.MethodGet, cinemaTarget+"/3/"+width, "", "", cookie); w.Code != 404 || f.calls != calls {
			t.Fatal(width, w.Code, f.calls)
		}
	}
}

func TestAdminTheaterImageFocus(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	put := func(body, origin string) *httptest.ResponseRecorder {
		return adminRequest(h, http.MethodPut, cinemaTarget+"/focus", body, origin, cookie)
	}
	valid := `{"expected_revision":4,"focus":{"x":0,"y":100}}`
	if w := put(valid, "https://attacker.example"); w.Code != 403 || f.calls != 0 {
		t.Fatal("foreign origin", w.Code, f.calls)
	}
	want, err := cinemaimage.NewFocus(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if w := put(valid, "http://localhost:3000"); w.Code != 200 || f.revision != 4 || f.focus != want || !strings.Contains(w.Body.String(), `"focus":{"x":0,"y":100}`) {
		t.Fatal(w.Code, f, w.Body.String())
	}
	if w := put(`{"expected_revision":4,"focus":null}`, "http://localhost:3000"); w.Code != 200 || !f.focus.IsZero() || strings.Contains(w.Body.String(), "focus") {
		t.Fatal(w.Code, f, w.Body.String())
	}
	calls := f.calls
	for _, body := range []string{`{}`, `null`, `{"expected_revision":4}`, `{"focus":null}`, `{"expected_revision":-1,"focus":null}`, `{"expected_revision":4,"focus":{}}`, `{"expected_revision":4,"focus":{"x":1}}`, `{"expected_revision":4,"focus":{"x":101,"y":0}}`, `{"expected_revision":4,"focus":{"x":1.5,"y":0}}`, `{"expected_revision":4,"focus":{"x":1,"y":-1}}`, `{"expected_revision":4,"focus":{"x":1,"y":1,"z":1}}`, `{"expected_revision":4,"focus":"50 40"}`, `{"expected_revision":4,"focus":null,"extra":1}`} {
		if w := put(body, "http://localhost:3000"); w.Code != 400 || f.calls != calls {
			t.Fatal(body, w.Code, f.calls)
		}
	}
}

func TestAdminTheaterImageUploadFocus(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	plain, media := cinemaMultipart(t, []string{"expected_revision", "image"}, 10)
	boundary := strings.TrimPrefix(media, "multipart/form-data; boundary=")
	field := func(name, value string) string {
		return "--" + boundary + "\r\nContent-Disposition: form-data; name=\"" + name + "\"\r\n\r\n" + value + "\r\n"
	}
	want, err := cinemaimage.NewFocus(33, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, fields string
		status       int
		focus        cinemaimage.Focus
	}{
		{"none", "", 200, cinemaimage.Focus{}},
		{"both", field("focus_x", "33") + field("focus_y", "5"), 200, want},
		{"only_x", field("focus_x", "33"), 400, cinemaimage.Focus{}},
		{"duplicate", field("focus_x", "33") + field("focus_x", "33") + field("focus_y", "5"), 400, cinemaimage.Focus{}},
		{"outside", field("focus_x", "101") + field("focus_y", "5"), 400, cinemaimage.Focus{}},
		{"not_a_number", field("focus_x", "a") + field("focus_y", "5"), 400, cinemaimage.Focus{}},
		{"too_long", field("focus_x", "33333") + field("focus_y", "5"), 400, cinemaimage.Focus{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.focus = cinemaimage.Focus{}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, cinemaTarget, bytes.NewReader(append([]byte(tc.fields), plain...)))
			req.AddCookie(cookie)
			req.Header.Set("Origin", "http://localhost:3000")
			req.Header.Set("Content-Type", media)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status || f.focus != tc.focus {
				t.Fatal(w.Code, f.focus, w.Body.String())
			}
		})
	}
}

func TestAdminTheaterImagesEnvelopeFraming(t *testing.T) {
	f := &theaterImageFake{}
	h := cinemaAdminHandler(t, f)
	cookie := loginAdmin(t, h, "password")
	valid, media := cinemaMultipart(t, []string{"expected_revision", "image"}, 10)
	for _, tc := range []struct {
		name   string
		body   []byte
		media  string
		size   int64
		status int
	}{
		{"epilogue", append(append([]byte(nil), valid...), []byte("hidden trailing body")...), media, -1, 400},
		{"truncated", valid[:len(valid)-10], media, -1, 400},
		{"preamble", append([]byte("unexpected\r\n"), valid...), media, -1, 400},
		{"mixed_type", valid, strings.Replace(media, "form-data", "mixed", 1), -1, 400},
		{"oversize_unknown_length", append(append([]byte(nil), valid...), make([]byte, cinemaimage.MaxBody)...), media, -1, 413},
		{"oversize_declared", valid, media, cinemaimage.MaxBody + 1, 413},
		{"noncanonical_revision", bytes.Replace(valid, []byte("\r\n0\r\n"), []byte("\r\n01\r\n"), 1), media, -1, 400},
		{"field_cap", bytes.Replace(valid, []byte("\r\n0\r\n"), []byte("\r\n00000000000000000\r\n"), 1), media, -1, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, cinemaTarget, bytes.NewReader(tc.body))
			req.ContentLength = tc.size
			req.AddCookie(cookie)
			req.Header.Set("Origin", "http://localhost:3000")
			req.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
func TestAdminTheaterImagesErrorMappings(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{cinemaimage.ErrURL, 400, "invalid_image_url"}, {cinemaimage.ErrNotFound, 404, "theater_not_found"}, {cinemaimage.ErrImageNotFound, 404, "cinema_image_not_found"}, {cinemaimage.ErrConflict, 409, "cinema_image_conflict"},
		{cinemaimage.ErrTooLarge, 413, "cinema_image_too_large"}, {cinemaimage.ErrUnsupported, 415, "cinema_image_unsupported"}, {cinemaimage.ErrInvalid, 422, "cinema_image_invalid"}, {cinemaimage.ErrDownload, 502, "cinema_image_download_failed"},
		{cinemaimage.ErrBusy, 503, "cinema_image_busy"}, {cinemaimage.ErrStorage, 503, "cinema_images_unavailable"}, {cinemaimage.ErrImportUnavailable, 503, "cinema_image_import_unavailable"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			f := &theaterImageFake{err: tc.err}
			h := cinemaAdminHandler(t, f)
			cookie := loginAdmin(t, h, "password")
			w := adminRequest(h, http.MethodPost, cinemaTarget+"/import", `{"expected_revision":0,"url":"https://private-secret.example/photo"}`, "http://localhost:3000", cookie)
			var envelope struct {
				Error struct {
					Code string `json:"code"`
				}
			}
			if json.Unmarshal(w.Body.Bytes(), &envelope) != nil || w.Code != tc.status || envelope.Error.Code != tc.code || strings.Contains(w.Body.String(), "private-secret") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
