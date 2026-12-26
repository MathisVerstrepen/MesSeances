package notrebilletterie

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

type fakeGetter map[string]string

func (g fakeGetter) Catalog(_ context.Context, cinema, calendar string) ([]byte, error) {
	return g.get(cinema + "/" + calendar)
}

func (g fakeGetter) FilmPage(_ context.Context, path string) ([]byte, error) { return g.get(path) }
func (fakeGetter) RequestCount() int                                         { return 5 }

func (g fakeGetter) get(key string) ([]byte, error) {
	if body, ok := g[key]; ok {
		return []byte(body), nil
	}
	return nil, errors.New("unreachable " + key)
}

const (
	// 2026-12-23T20:15+01:00 is 1798053300.
	testCatalog = `{"shows":[
{"id":"1606","title":"3670","infos":null,"seances":[
 {"id":4900,"timestamp":1797966900,"hall":{"code":"GEO"},"aff":true,"availability":"R","unavailable_message_code":1},
 {"id":4901,"timestamp":1798053300,"hall":{"code":"GEO"},"aff":true,"availability":"O","unavailable_message_code":0},
 {"id":4902,"timestamp":1798068600,"hall":{"code":"GEO"},"aff":true,"availability":"V","unavailable_message_code":0}]},
{"id":"1454","title":"NOTRE SALUT","infos":null,"seances":[
 {"id":4903,"timestamp":1799065800,"hall":{"code":"GEO"},"aff":true,"availability":"R","unavailable_message_code":0}]},
{"id":"1611","title":"MARIAGE AU GO\u0092T &amp; CO","infos":"<div><b>COUP DE C\u008cUR</b></div><font size='4'>Une  histoire<br>simple.</font>","seances":[
 {"id":4904,"timestamp":1798140600,"hall":{"code":"GEO"},"aff":true,"availability":"R","unavailable_message_code":3},
 {"id":4905,"timestamp":1798140600,"hall":{"code":"CONF"},"aff":true,"availability":"V","unavailable_message_code":0},
 {"id":4906,"timestamp":1798140600,"hall":{"code":"GEO"},"aff":false,"availability":"V","unavailable_message_code":0}]}
],"params":{}}`
	testClosed = `{"error":true,"errorType":"SiriusError","message":"Désolé, l'accès à ce calendrier n'est pas encore autorisé...","code":500}`
	testIndex  = `<html><a href="/cinema-le-melies/3670?show_session=9946">x</a><a href="/cinema-le-melies/3670?show_session=9947">x</a><a href="/cinema-le-melies/plus-tard?show_session=9999">x</a><a href="/cinema-le-melies/calendrier-des-seances">x</a><a href="/spectacles/danse?show_session=1">x</a></html>`
	testFilm   = `<html><body><div><div class="font-semibold"> Nouveau Ciné-Club</div><h1><span> 3670 </span></h1><div class="text-lg"> de Joon-ho Park et Ana Doe</div></div>
<a href="https://larose.notre-billetterie.fr/billets?kld=CINE2627&amp;spec=1606&amp;site=CINE">Achetez</a>
<div class="font-[500]">Corée du Sud / VOSFTR (Coréen) / 2h04 / Drame / Avec Youhyun Cho</div>
<div class="field field--name-field-texte"><p><span>Cheol-jun a fui.</span></p><p>« Un beau film. »</p></div>
<div class="lb_session-accordion-item"><span data-day="23" data-month="Décembre" data-year="2026"><span>Mer.</span></span><span class="lb_session-hour ms-2"> 20:15</span><span data-term-name="rencontre-realisateur"> Rencontre réalisateur </span></div>
<div class="lb_session-accordion-item"><span data-day="24" data-month="Décembre" data-year="2026"></span><span class="lb_session-hour"> 00:35</span></div></body></html>`
	testLater = `<html><h1>Plus tard</h1></html>`
)

func testGetter() fakeGetter {
	return fakeGetter{"larose/CINE2627": testCatalog, laRoseIndex: testIndex, laRoseIndex + "/3670": testFilm, laRoseIndex + "/plus-tard": testLater}
}

func testSyncOptions() SyncOptions {
	return SyncOptions{From: "2026-12-23", Now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC), Sources: []Source{{Cinema: "larose", Name: "Le Méliès", Address: "11 rue Traversière", PostalCode: "59650", City: "Villeneuve-d'Ascq", Calendar: "CINE{season}", Hall: "GEO", FilmPages: FilmPagesLaRose}}}
}

func sync(t *testing.T, g fakeGetter, o SyncOptions) (map[string]schedule.ShowtimeRecord, SyncSummary) {
	t.Helper()
	data, summary, err := Sync(t.Context(), g, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]schedule.ShowtimeRecord{}
	for _, s := range data.Showtimes {
		byID[s.ProviderShowingID] = s
	}
	if summary.Showtimes != len(byID) || summary.Cinemas != len(data.Theaters) {
		t.Fatalf("summary=%+v", summary)
	}
	return byID, summary
}

func TestSyncPublishesPublicSessions(t *testing.T) {
	byID, summary := sync(t, testGetter(), testSyncOptions())
	if len(byID) != 3 || summary.Movies != 2 || summary.Skipped != 2 || summary.Closed != 0 || summary.FilmPageFailures != 0 || summary.Requests != 5 {
		t.Fatalf("summary=%+v sessions=%v", summary, byID)
	}
	a := byID["larose-4901"]
	if a.ID != "notrebilletterie-showing-larose-4901" || a.TheaterID != "notrebilletterie-larose" || a.ServiceDate != "2026-12-23" || a.Language != schedule.LanguageVOSTFR || a.ProviderVersion != "VOSFTR" || a.EndTime.Sub(a.StartTime) != 124*time.Minute || a.BookingURL != "https://larose.notre-billetterie.fr/billets?kld=CINE2627&spec=1606&seance=4901" {
		t.Fatalf("showtime=%+v", a)
	}
	if !reflect.DeepEqual(a.Labels, []schedule.SessionLabel{schedule.LabelFilmTeam, schedule.LabelCineClub}) {
		t.Fatalf("labels=%v", a.Labels)
	}
	if a.Movie.Title != "3670" || !slices.Equal(a.Movie.SourceDirectors, []string{"Joon-ho Park", "Ana Doe"}) || a.Movie.RuntimeMinutes != 124 || a.Movie.Overview != "Cheol-jun a fui." {
		t.Fatalf("movie=%+v", a.Movie)
	}
	// A session after midnight belongs to the previous day's programme.
	if b := byID["larose-4902"]; b.ServiceDate != "2026-12-23" || !slices.Equal(b.Labels, []schedule.SessionLabel{schedule.LabelCineClub}) {
		t.Fatalf("showtime=%+v", b)
	}
	// A session sold at the desk only is public, without booking link; a film
	// without page keeps what the ticketing site says.
	if c := byID["larose-4904"]; c.BookingURL != "" || c.Language != "" || c.ProviderVersion != "" || !c.EndTime.Equal(c.StartTime) || c.Movie.Title != "MARIAGE AU GO’T & CO" || c.Movie.Overview != "Une histoire simple." || c.Movie.RuntimeMinutes != 0 {
		t.Fatalf("showtime=%+v", c)
	}
}

// larose.fr only completes the catalog: without it, every session stays.
func TestSyncToleratesFilmPageFailures(t *testing.T) {
	for name, change := range map[string]func(fakeGetter){
		"index":      func(g fakeGetter) { delete(g, laRoseIndex) },
		"redesigned": func(g fakeGetter) { g[laRoseIndex] = "<html></html>" },
		"film":       func(g fakeGetter) { delete(g, laRoseIndex+"/3670") },
		"film shape": func(g fakeGetter) { g[laRoseIndex+"/3670"] = "<html></html>" },
	} {
		g := testGetter()
		change(g)
		byID, summary := sync(t, g, testSyncOptions())
		if len(byID) != 3 || summary.FilmPageFailures != 1 || byID["larose-4901"].Language != "" {
			t.Fatalf("%s summary=%+v", name, summary)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Sync(ctx, testGetter(), testSyncOptions()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled err=%v", err)
	}
}

func TestSyncPublishesClosedCinemasWithoutSessions(t *testing.T) {
	for name, body := range map[string]string{"paused": testClosed, "unknown": "why...\n"} {
		options := testSyncOptions()
		options.Sources = append(options.Sources, Source{Cinema: "ville-barentin", Name: "Théâtre Montdory", Address: "Rue du Général Giraud", PostalCode: "76360", City: "Barentin", Calendar: "CINE"})
		g := testGetter()
		g["ville-barentin/CINE"] = body
		byID, summary := sync(t, g, options)
		if len(byID) != 3 || summary.Cinemas != 2 || summary.Closed != 1 {
			t.Fatalf("%s summary=%+v", name, summary)
		}
		g["larose/CINE2627"] = body
		if _, _, err := Sync(t.Context(), g, options); !errors.Is(err, ErrAllClosed) {
			t.Fatalf("%s all closed err=%v", name, err)
		}
	}
}

func TestCalendarsFollowTheSeason(t *testing.T) {
	for day, want := range map[string][]string{
		"2026-12-23": {"CINE2627"}, "2027-06-30": {"CINE2627"}, "2027-07-01": {"CINE2728", "CINE2627"}, "2027-09-30": {"CINE2728", "CINE2627"}, "2027-10-01": {"CINE2728"}, "2099-12-01": {"CINE9900"},
	} {
		date, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		if got := calendars("CINE{season}", date); !slices.Equal(got, want) {
			t.Fatalf("%s calendars=%v", day, got)
		}
		if got := calendars("CINE", date); !slices.Equal(got, []string{"CINE"}) {
			t.Fatalf("%s fixed calendar=%v", day, got)
		}
	}
	// In summer a session listed by both calendars is published once.
	g := testGetter()
	g["larose/CINE2728"] = testCatalog
	options := testSyncOptions()
	options.Now = time.Date(2027, 7, 2, 12, 0, 0, 0, time.UTC)
	if byID, summary := sync(t, g, options); len(byID) != 3 || summary.Skipped != 2 || !strings.Contains(byID["larose-4901"].BookingURL, "kld=CINE2728&") {
		t.Fatalf("summary=%+v", summary)
	}
}

func TestSyncRejectsUnrecognizedCatalogs(t *testing.T) {
	for name, body := range map[string]string{
		"text": "<html></html>", "no shows": `{}`, "shows null": `{"shows":null}`, "shows object": `{"shows":{"1":{}}}`,
		"show id":          strings.Replace(testCatalog, `"id":"1606"`, `"id":"x"`, 1),
		"title":            strings.Replace(testCatalog, `"title":"3670"`, `"title":" "`, 1),
		"repeated session": strings.Replace(testCatalog, `"id":4902`, `"id":4901`, 1),
		"start":            strings.Replace(testCatalog, `"timestamp":1798053300`, `"timestamp":0`, 1),
		"availability":     strings.Replace(testCatalog, `"availability":"O"`, `"availability":""`, 1),
	} {
		g := testGetter()
		g["larose/CINE2627"] = body
		_, _, err := Sync(t.Context(), g, testSyncOptions())
		var failed *schedule.SourceError
		if !errors.Is(err, ErrShape) || !errors.As(err, &failed) || failed.Key != "larose" {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	options := testSyncOptions()
	options.Sources = nil
	if _, _, err := Sync(t.Context(), testGetter(), options); !errors.Is(err, ErrNoSources) {
		t.Fatalf("no source err=%v", err)
	}
	for name, change := range map[string]func(*Source){
		"cinema": func(s *Source) { s.Cinema = "La Rose" }, "name": func(s *Source) { s.Name = " " }, "address": func(s *Source) { s.Address = "" },
		"postal code": func(s *Source) { s.PostalCode = "5965" }, "city": func(s *Source) { s.City = "" }, "calendar": func(s *Source) { s.Calendar = "" },
		"calendar code": func(s *Source) { s.Calendar = "CINE{year}" }, "film pages": func(s *Source) { s.FilmPages = "autre" },
	} {
		options := testSyncOptions()
		change(&options.Sources[0])
		if _, _, err := Sync(t.Context(), testGetter(), options); !errors.Is(err, ErrShape) {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	options = testSyncOptions()
	options.Sources = append(options.Sources, options.Sources[0])
	if _, _, err := Sync(t.Context(), testGetter(), options); !errors.Is(err, ErrShape) {
		t.Fatalf("repeated source err=%v", err)
	}
	g := testGetter()
	delete(g, "larose/CINE2627")
	if _, _, err := Sync(t.Context(), g, testSyncOptions()); err == nil || errors.Is(err, ErrShape) {
		t.Fatalf("transport err=%v", err)
	}
}

func TestLaRoseAttributes(t *testing.T) {
	for line, want := range map[string]filmDetails{
		"France / Version française / 1h29 / Animation":       {language: schedule.LanguageVF, version: "Version française", runtime: 89},
		"Mexique, Brésil / VOSTFR (Espagnol) / Drame / 45min": {language: schedule.LanguageVOSTFR, version: "VOSTFR", runtime: 45},
		"France / Comédie / 2h":                               {runtime: 120},
		"Tout public":                                         {},
		"1h30 / VF":                                           {},
	} {
		var d filmDetails
		if d.addAttributes(line); !reflect.DeepEqual(d, want) {
			t.Fatalf("%q details=%+v", line, d)
		}
	}
}
