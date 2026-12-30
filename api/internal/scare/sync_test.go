package scare

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

type fixtureGetter struct {
	pages   [][]byte
	queries []Query
	fail    bool
}

func (g *fixtureGetter) Lines(_ context.Context, q Query) ([]byte, error) {
	g.queries = append(g.queries, q)
	if g.fail {
		return nil, errors.New("synthetic transport failure")
	}
	return g.pages[len(g.queries)-1], nil
}

func (g *fixtureGetter) RequestCount() int { return len(g.queries) }

func row(cinema, show, film, title, start string) map[string]any {
	return map[string]any{
		"cineid": json.Number(cinema), "cinenom": "Le  Studio", "cineadresse": "2 rue X", "cinecp": "6000", "cineville": "Nice",
		"_coords.lat": 43.7, "_coords.lon": 7.26, "filmid": film, "filmtitle": title, "duree": 103,
		"filmstoryline": "Une histoire.", "filmgenre": "Drame, Comédie", "showid": show, "showstart": start,
		"showend": "", "filmversion": "VERSION_ORIGINAL", "filmaudio": "7.1", "showurl": "https://studio.cine.boutique/media/" + film + "?showId=" + show,
	}
}

func page(t *testing.T, next string, rows ...map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"total": len(rows), "next": next, "results": rows})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func run(g *fixtureGetter, cinemas ...string) (schedule.Dataset, SyncSummary, error) {
	sources := make([]Source, len(cinemas))
	for i, c := range cinemas {
		sources[i] = Source{CinemaID: c}
	}
	return Sync(context.Background(), g, SyncOptions{From: "2026-11-25", Now: time.Date(2026, 11, 25, 8, 0, 0, 0, time.UTC), Sources: sources})
}

func TestSyncPaginatesAndMapsRows(t *testing.T) {
	next := "https://datacinesindes.fr/data-fair/api/v1/datasets/lyxgxtgaz5zfv0zu0fa11xq8/lines?size=10000&after=1854%2C1795628700000%2C40%2C190619"
	silent := row("1854", "13", "", "Nosferatu", "2026-11-26T20:00:00+01:00")
	silent["filmversion"], silent["duree"] = "VERSION_MUET", 94
	local := row("1854", "12", "F2", "Film local", "2026-11-27T00:30:00+0100")
	local["filmversion"], local["filmaudio"], local["showend"] = "VERSION_LOCAL", "ST,7.1", "2026-11-27T02:10:00+0100"
	local["evenement"] = "Ciné - D&eacute;bat"
	g := &fixtureGetter{pages: [][]byte{
		page(t, next, row("1854", "11", "F1", "  Grand  film ", "2026-11-25T14:00:00+0100"), local),
		page(t, "", silent, row("1000035", "a99", "F1", "Autre", "2026-11-25T18:00:00+01:00")),
	}}
	data, summary, err := run(g, "1854", "1000035")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"duree", "evenement", "filmposter", "filmdirector", "_donnees_imdb.id"} {
		if !strings.Contains(g.queries[0].URL(), field) {
			t.Fatalf("%s is not requested", field)
		}
	}
	if len(g.queries) != 2 || g.queries[1].After != "1854,1795628700000,40,190619" || !strings.Contains(g.queries[0].URL(), "cineid_in=1854%2C1000035") || !strings.Contains(g.queries[0].URL(), "showstart_gte=2026-11-25") {
		t.Fatalf("queries=%+v", g.queries)
	}
	if summary.Cinemas != 2 || summary.Showtimes != 4 || summary.Skipped != 0 || summary.Requests != 2 || len(data.Theaters) != 2 {
		t.Fatalf("summary=%+v", summary)
	}
	theater := data.Theaters[0]
	if theater.ID != "scare-1854" || theater.Name != "Le Studio" || theater.PostalCode != "06000" || theater.Latitude == nil {
		t.Fatalf("theater=%+v", theater)
	}
	byID := map[string]schedule.ShowtimeRecord{}
	for _, s := range data.Showtimes {
		byID[s.ProviderShowingID] = s
	}
	first := byID["1854-11"]
	if first.Movie.ProviderID != "1854-F1" || first.Movie.Title != "Grand film" || first.Movie.RuntimeMinutes != 103 || first.Language != schedule.LanguageVOSTFR || first.ProviderVersion != "VERSION_ORIGINAL" || !first.EndTime.Equal(first.StartTime.Add(103*time.Minute)) || len(first.Movie.Genres) != 2 || first.BookingURL == "" {
		t.Fatalf("first=%+v", first)
	}
	overnight := byID["1854-12"]
	if overnight.ServiceDate != "2026-11-26" || overnight.Language != schedule.LanguageVFSTF || !overnight.EndTime.Equal(overnight.StartTime.Add(100*time.Minute)) {
		t.Fatalf("overnight=%+v", overnight)
	}
	if !slices.Equal(overnight.Labels, []schedule.SessionLabel{schedule.LabelDebate}) || first.Labels != nil {
		t.Fatalf("labels=%v/%v", overnight.Labels, first.Labels)
	}
	mute := byID["1854-13"]
	if mute.Language != "" || mute.ProviderVersion != "VERSION_MUET" || !strings.HasPrefix(mute.Movie.ProviderID, "1854-t") || mute.Movie.RuntimeMinutes != 94 {
		t.Fatalf("silent=%+v", mute)
	}
	if other := byID["1000035-a99"]; other.Movie.ProviderID != "1000035-F1" || other.TheaterID != "scare-1000035" {
		t.Fatalf("film ids must be scoped by cinema: %+v", other)
	}
}

// A film completed by a later row (runtime) must give every session the same
// record, or publication rejects the snapshot.
func TestSyncBindsSessionsToTheMergedFilm(t *testing.T) {
	first := row("1854", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")
	first["duree"] = 0
	second := row("1854", "2", "F1", "Film", "2026-11-25T18:00:00+01:00")
	g := &fixtureGetter{pages: [][]byte{page(t, "", first, second)}}
	data, _, err := run(g, "1854")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatalf("publication: %v", err)
	}
	for _, s := range data.Showtimes {
		if s.Movie.RuntimeMinutes != 103 || !s.EndTime.Equal(s.StartTime.Add(103*time.Minute)) {
			t.Fatalf("session=%+v", s)
		}
	}
}

// Some platforms publish HTML entities in displayed fields. They are decoded
// for display, while the title digest identifying a film without platform id
// keeps reading the published title: identifiers already stored do not change.
func TestSyncDecodesHTMLEntities(t *testing.T) {
	r := row("7033772", "1", "", "Les filles d&rsquo;Abraham", "2026-11-25T14:00:00+01:00")
	r["cinenom"], r["cineville"], r["filmgenre"] = "L&rsquo;&Eacute;cran", "Saint-&Eacute;tienne", "Com&eacute;die"
	r["filmstoryline"] = "Espoir &#8211; L&#x2019;âge d&amp;or,&nbsp;suite."
	g := &fixtureGetter{pages: [][]byte{page(t, "", r)}}
	data, _, err := run(g, "7033772")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Theaters) != 1 || data.Theaters[0].Name != "L’Écran" || data.Theaters[0].City != "Saint-Étienne" || len(data.Showtimes) != 1 {
		t.Fatalf("data=%+v", data)
	}
	movie := data.Showtimes[0].Movie
	if movie.Title != "Les filles d’Abraham" || movie.Overview != "Espoir – L’âge d&or, suite." || !slices.Equal(movie.Genres, []string{"Comédie"}) {
		t.Fatalf("movie=%+v", movie)
	}
	// Production identifier of this film before entities were decoded.
	if movie.ProviderID != "7033772-t5e9d50449a11a240" {
		t.Fatalf("provider id=%s", movie.ProviderID)
	}
}

// Le Luxor's ticketing prefixes its session numbers ("p1009-27016").
func TestSyncReadsHyphenatedSessionIDs(t *testing.T) {
	g := &fixtureGetter{pages: [][]byte{page(t, "", row("4297122", "p1009-27016", "1000037190", "Film", "2026-11-25T14:00:00+01:00"))}}
	data, summary, err := run(g, "4297122")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Showtimes != 1 || summary.Skipped != 0 || data.Showtimes[0].ID != "scare-showing-4297122-p1009-27016" {
		t.Fatalf("summary=%+v showtimes=%+v", summary, data.Showtimes)
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatalf("publication: %v", err)
	}
}

func TestSyncSkipsUnmappableRows(t *testing.T) {
	bad := []map[string]any{
		row("1854", "", "F1", "Sans séance", "2026-11-25T14:00:00+01:00"),
		row("1854", "2", "F1", " ", "2026-11-25T14:00:00+01:00"),
		row("1854", "3", "F1", "Sans date", ""),
		row("1854", "1", "F1", "Doublon", "2026-11-25T16:00:00+01:00"),
	}
	unknown := row("1854", "4", "F1", "Version", "2026-11-25T18:00:00+01:00")
	unknown["filmversion"] = "VFQ"
	badURL := row("1854", "5", "F9", "Lien", "2026-11-25T20:00:00+01:00")
	badURL["showurl"] = "https://user@evil.example/x"
	rows := append([]map[string]any{row("1854", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")}, bad...)
	rows = append(rows, unknown, badURL)
	g := &fixtureGetter{pages: [][]byte{page(t, "", rows...)}}
	data, summary, err := run(g, "1854", "2000001")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Showtimes != 2 || summary.Skipped != 5 || summary.EmptyCinemas != 1 || summary.Cinemas != 1 {
		t.Fatalf("summary=%+v", summary)
	}
	for _, s := range data.Showtimes {
		if s.ProviderShowingID == "1854-5" && s.BookingURL != "" {
			t.Fatal("unsafe booking URL kept")
		}
	}
}

func TestSyncRejectsInvalidSourcesPagesAndTransport(t *testing.T) {
	g := &fixtureGetter{}
	if _, _, err := run(g); !errors.Is(err, ErrNoSources) {
		t.Fatalf("no sources err=%v", err)
	}
	for _, bad := range [][]string{{"0"}, {"12a"}, {"1854", "1854"}} {
		if _, _, err := run(g, bad...); !errors.Is(err, ErrShape) {
			t.Fatalf("sources=%v err=%v", bad, err)
		}
	}
	if len(g.queries) != 0 {
		t.Fatal("invalid sources reached the network")
	}
	for _, body := range [][]byte{
		[]byte(`{"total":1}`),
		[]byte(`not json`),
		page(t, "https://evil.example/data-fair/api/v1/datasets/x/lines?after=1", row("1854", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")),
		page(t, "", row("999", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")),
	} {
		g = &fixtureGetter{pages: [][]byte{body}}
		if _, _, err := run(g, "1854"); !errors.Is(err, ErrShape) {
			t.Fatalf("body=%s err=%v", body, err)
		}
	}
	g = &fixtureGetter{fail: true}
	if data, _, err := run(g, "1854"); err == nil || len(data.Showtimes) != 0 {
		t.Fatal("transport failure published a snapshot")
	}
}

func TestRuntimeAndAttributes(t *testing.T) {
	for raw, want := range map[string]int{"": 0, "0": 0, "-3": 0, "96": 96, "400": 400, "6180": 103, "4860": 81, "x": 0} {
		if got := RuntimeMinutes(json.Number(raw)); got != want {
			t.Fatalf("runtime %q=%d want %d", raw, got, want)
		}
	}
	for _, test := range []struct {
		version, audio string
		language       schedule.Language
		known          bool
	}{
		{"VF", "", schedule.LanguageVF, true}, {"VO", "", schedule.LanguageVO, true}, {"VO", "ST", schedule.LanguageVOSTFR, true},
		{"VOST", "ST,7.1", schedule.LanguageVOSTFR, true}, {"VERSION_ORIGINAL_LOCAL", "5.1", schedule.LanguageVF, true},
		{"VERSION_LOCAL", "ST", schedule.LanguageVFSTF, true}, {"", "", "", true}, {"VERSION_MUET", "", "", true}, {"VFQ", "", "", false},
	} {
		language, _, known := Attributes(Row{Version: test.version, Audio: Audio(test.audio)})
		if language != test.language || known != test.known {
			t.Fatalf("%+v got %s %v", test, language, known)
		}
	}
}

func TestClientRejectsInvalidQueryBeforeNetwork(t *testing.T) {
	c := &Client{}
	for _, q := range []Query{{From: "2026-11-25"}, {Cinemas: []string{"x"}, From: "2026-11-25"}, {Cinemas: []string{"1"}, From: "25/11"}, {Cinemas: []string{"1"}, From: "2026-11-25", After: "a&b=c"}} {
		_, err := c.Lines(t.Context(), q)
		var requestErr *syncproxy.RequestError
		if !errors.As(err, &requestErr) || requestErr.Kind != syncproxy.FailureInvalidURL {
			t.Fatalf("query=%+v err=%v", q, err)
		}
	}
	if _, err := NewClient(ClientConfig{}); err == nil {
		t.Fatal("client without proxies accepted")
	}
}

func TestGenresDropsNullPlaceholder(t *testing.T) {
	for raw, want := range map[string][]string{
		"null":                nil,
		" NULL ":              nil,
		"Drame, null,Comédie": {"Drame", "Comédie"},
		"Nullité":             {"Nullité"},
		"":                    nil,
	} {
		if got := Genres(raw); !slices.Equal(got, want) {
			t.Fatalf("Genres(%q)=%q want %q", raw, got, want)
		}
	}
}

// The events are those published on 2026-12-22.
func TestLabelsReadTheEventUnlessItIsTheTitle(t *testing.T) {
	for _, test := range []struct {
		title, event string
		want         []schedule.SessionLabel
	}{
		{"Grande Chamaille", "Grande Chamaille + présence équipe du film", []schedule.SessionLabel{schedule.LabelFilmTeam}},
		{"Film", "Avant-première : rencontre réalisateur", []schedule.SessionLabel{schedule.LabelFilmTeam}},
		{"Film", "Discussion", []schedule.SessionLabel{schedule.LabelDebate}},
		{"Film", "Ciné - Club", []schedule.SessionLabel{schedule.LabelCineClub}},
		{"Le Grand Débat", "LE GRAND DEBAT", nil},
		{"Film", "RDV DU MARDI 3€ SENIOR", nil},
		{"Film", "", nil},
	} {
		if got := Labels(Row{Title: test.title, Event: test.event}); !slices.Equal(got, test.want) {
			t.Errorf("%s / %s: labels=%v", test.title, test.event, got)
		}
	}
}

// The rows of one film may not all carry its poster, director and TMDB ID.
func TestSyncCarriesFilmEvidence(t *testing.T) {
	const poster = "https://cinemedia.cine.digital/medias/1/5e/5ecd4de5-0434-4dd2-b511-53b7a4a509f5.jpeg"
	bare := row("1854", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")
	full := row("1854", "2", "F1", "Film", "2026-11-25T18:00:00+01:00")
	full["filmposter"], full["filmdirector"], full["_donnees_imdb.id"] = poster, "Tomm Moore, Nora Twomey", 42
	g := &fixtureGetter{pages: [][]byte{page(t, "", bare, full)}}
	data, _, err := run(g, "1854")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatalf("publication: %v", err)
	}
	for _, s := range data.Showtimes {
		if s.Movie.PosterURL != poster || s.Movie.SourceTMDBID != 42 || !slices.Equal(s.Movie.SourceDirectors, []string{"Tomm Moore", "Nora Twomey"}) {
			t.Fatalf("movie=%+v", s.Movie)
		}
	}
}

func TestTMDBIDIsOptional(t *testing.T) {
	for raw, want := range map[string]TMDBID{
		`{"_donnees_imdb.id":42}`: 42, `{"_donnees_imdb.id":"42"}`: 42, `{}`: 0, `{"_donnees_imdb.id":null}`: 0,
		`{"_donnees_imdb.id":""}`: 0, `{"_donnees_imdb.id":-4}`: 0, `{"_donnees_imdb.id":1.5}`: 0, `{"_donnees_imdb.id":"tt12"}`: 0, `{"_donnees_imdb.id":[1]}`: 0,
	} {
		var r Row
		if err := json.Unmarshal([]byte(raw), &r); err != nil || r.TMDBID != want {
			t.Errorf("%s: id=%d err=%v", raw, r.TMDBID, err)
		}
	}
}

// Since 2026-12-30 some rows publish a lone channel layout as a number. It
// carries no subtitle flag, so the session reads as with the text "5.1".
func TestSyncReadsNumericAudio(t *testing.T) {
	numeric := row("1854", "1", "F1", "Film", "2026-11-25T14:00:00+01:00")
	numeric["filmversion"], numeric["filmaudio"] = "VF", 5.1
	text := row("1854", "2", "F1", "Film", "2026-11-25T18:00:00+01:00")
	text["filmversion"], text["filmaudio"] = "VF", "ST,5.1"
	g := &fixtureGetter{pages: [][]byte{page(t, "", numeric, text)}}
	data, summary, err := run(g, "1854")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Showtimes != 2 || summary.Skipped != 0 {
		t.Fatalf("summary=%+v", summary)
	}
	want := map[string]schedule.Language{"1854-1": schedule.LanguageVF, "1854-2": schedule.LanguageVFSTF}
	for _, s := range data.Showtimes {
		if s.Language != want[s.ProviderShowingID] {
			t.Errorf("%s: language=%s want %s", s.ProviderShowingID, s.Language, want[s.ProviderShowingID])
		}
	}
}

func TestAudioAcceptsOnlyTextAndNumbers(t *testing.T) {
	for raw, want := range map[string]Audio{`"ST,7.1"`: "ST,7.1", `5.1`: "5.1", `7`: "7", `""`: "", `null`: ""} {
		var r Row
		if err := json.Unmarshal([]byte(`{"filmaudio":`+raw+`}`), &r); err != nil || r.Audio != want {
			t.Errorf("%s: audio=%q err=%v", raw, r.Audio, err)
		}
	}
	for _, raw := range []string{`true`, `["ST"]`, `{"a":1}`} {
		if _, _, err := DecodePage([]byte(`{"total":1,"results":[{"filmaudio":` + raw + `}]}`)); !errors.Is(err, ErrShape) {
			t.Errorf("%s: err=%v", raw, err)
		}
	}
}

func TestPosterURLKeepsKnownHosts(t *testing.T) {
	const uuid = "c7/c7c1606f-3b82-4c32-9670-22dadc37d851.jpeg"
	for raw, want := range map[string]string{
		"https://cinemedia.cine.digital/medias/1/" + uuid:                                  "https://cinemedia.cine.digital/medias/1/" + uuid,
		"https://estensemble.cineoffice.fr/img/" + uuid:                                    "https://estensemble.cineoffice.fr/img/" + uuid,
		"https://images.monnaie-services.com/movie_poster/600/FRELBC0/XQF38NIA.jpg":        "https://images.monnaie-services.com/movie_poster/600/FRELBC0/XQF38NIA.webp",
		"https://fr.web.img5.acsta.net/img/14/7d/147dc77df6d6e08f86ed59dca9e15cc1.jpg":     "https://fr.web.img5.acsta.net/img/14/7d/147dc77df6d6e08f86ed59dca9e15cc1.jpg",
		"https://cinemedia2.cinedigitalmanager.com/medias//2/" + uuid:                      "",
		"https://cinemedia.cine.digital/medias/1/f1/f6e156c9-a552-41e0-a1d9-b3680cfafbd7.": "",
		"http://cinemedia.cine.digital/medias/1/" + uuid:                                   "",
		"https://evil.example/poster.jpg":                                                  "",
		"null":                                                                             "", "": "",
	} {
		if got := PosterURL(raw); got != want {
			t.Errorf("PosterURL(%q)=%q want %q", raw, got, want)
		}
	}
}

func TestDirectors(t *testing.T) {
	for raw, want := range map[string][]string{
		"Andr&eacute; Kadi et Karine  Vézina": {"André Kadi", "Karine Vézina"},
		"Joe Russo, Anthony Russo":            {"Joe Russo", "Anthony Russo"},
		"Etienne Chatiliez":                   {"Etienne Chatiliez"},
		"null":                                nil,
		" , ":                                 nil,
		"":                                    nil,
	} {
		if got := Directors(raw); !slices.Equal(got, want) {
			t.Errorf("Directors(%q)=%q want %q", raw, got, want)
		}
	}
}
