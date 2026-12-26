package cinedigital

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

type fakeGetter map[string]string

func (g fakeGetter) Site(_ context.Context, cinema string) ([]byte, error) {
	return []byte(g[cinema]), nil
}
func (g fakeGetter) Catalog(_ context.Context, cinema, kind, token string) ([]byte, error) {
	if token != testToken {
		return nil, errors.New("token")
	}
	if body, ok := g[cinema+"/"+kind]; ok {
		return []byte(body), nil
	}
	return []byte(g[kind]), nil
}
func (fakeGetter) RequestCount() int { return 5 }

const (
	testSite    = `<html><head><meta charset="utf-8"><meta name="api_token" content="` + testToken + `"></head></html>`
	testOptions = `[{"id":1,"label":"VERSION_LOCAL"},{"id":2,"label":"VERSION_ORIGINAL"},{"id":3,"label":"VERSION_ORIGINAL_LOCAL"},{"id":4,"label":"VERSION_MUET"},{"id":5,"label":"SUBTITLE_OCAP"},{"id":6,"label":"PICTURE_3D"},{"id":7,"label":"PICTURE_2K"},{"id":8,"label":"VERSION_NEW"}]`
	testScreens = `[{"id":1,"screenlabel":"Grande salle","screennumber":1},{"id":2,"screenlabel":"","screennumber":2}]`
	testMedia   = `[{"id":41,"title":"LE  FILM &amp; MOI","duration":6000,"posterpath":"https://parisleciney.cineoffice.fr/img/1a/1a2b3c4d-1111-2222-3333-444455556666.jpg","storyline":" Une\nhistoire. ","allocineid":"1000014027"},{"id":42,"title":"LE MECANO","duration":0,"posterpath":"https://elsewhere.example/a.jpg","allocineid":""}]`
	testShows   = `[
{"id":90,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-12-26T20:00:00.000+0100","showend":"2026-12-26T21:45:00.000+0100","firstpartduration":5,"languagemediaoptionsid":3,"formatmediaoptionsid":null,"showsMediaoptionsCollection":[{"mediaoptionsid":{"id":5}},{"mediaoptionsid":{"id":6}}],"showcomment":"Séance Ciné Relax"},
{"id":91,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":2},"showtime":"2026-12-27T00:30:00.000+0100","showend":"2026-12-27T02:10:00.000+0100","firstpartduration":0,"languagemediaoptionsid":2,"showsMediaoptionsCollection":[{"mediaoptionsid":{"id":7}}],"showcomment":null},
{"id":92,"cinemaid":"parisleciney","mediaid":{"id":42},"screenid":{"id":1},"showtime":"2026-12-28T14:00:00.000+0100","showend":"","firstpartduration":5,"languagemediaoptionsid":4},
{"id":93,"cinemaid":"parisleciney","mediaid":{"id":99},"screenid":{"id":1},"showtime":"2026-12-28T14:00:00.000+0100","languagemediaoptionsid":1},
{"id":94,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-12-28T16:00:00.000+0100","languagemediaoptionsid":8},
{"id":95,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-12-28T18:00:00.000+0100","languagemediaoptionsid":1,"canceled":true},
{"id":96,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-12-28T09:00:00.000+0100","languagemediaoptionsid":1,"school":true},
{"id":89,"cinemaid":"parisleciney","mediaid":{"id":41},"screenid":{"id":1},"showtime":"2026-12-20T14:00:00.000+0100","languagemediaoptionsid":1}]`
)

func testGetter() fakeGetter {
	return fakeGetter{"parisleciney": testSite, "shows": testShows, "media": testMedia, "screens": testScreens, "mediaoptions": testOptions}
}

func testSyncOptions() SyncOptions {
	return SyncOptions{From: "2026-12-22", Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), Sources: []Source{{Cinema: "parisleciney", Name: "Le CiNey", Address: "126 boulevard Ney", PostalCode: "75018", City: "Paris"}}}
}

func TestSyncPublishesPublicSessions(t *testing.T) {
	data, summary, err := Sync(t.Context(), testGetter(), testSyncOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	if summary.Cinemas != 1 || summary.Movies != 2 || summary.Showtimes != 3 || summary.Skipped != 2 || summary.Requests != 5 || len(data.Showtimes) != 3 {
		t.Fatalf("summary=%+v", summary)
	}
	if th := data.Theaters[0]; th.ID != "cinedigital-parisleciney" || th.Name != "Le CiNey" || th.PostalCode != "75018" {
		t.Fatalf("theater=%+v", th)
	}
	byID := map[string]schedule.ShowtimeRecord{}
	for _, s := range data.Showtimes {
		byID[s.ProviderShowingID] = s
	}
	a := byID["parisleciney-90"]
	if a.ID != "cinedigital-showing-parisleciney-90" || a.Language != schedule.LanguageVFSTF || a.Format != schedule.Format3D || a.Room != "Grande salle" || a.FirstPartDurationMinutes != 5 || a.EndTime.Sub(a.StartTime) != 105*time.Minute || a.BookingURL != "https://parisleciney.cine.boutique/media/41?showId=90" || !slices.Contains(a.Labels, schedule.LabelRelaxed) {
		t.Fatalf("showtime=%+v", a)
	}
	if a.Movie.Title != "LE FILM & MOI" || a.Movie.RuntimeMinutes != 100 || a.Movie.Overview != "Une histoire." || a.Movie.PosterURL == "" || a.Movie.SourceAllocineID != "1000014027" {
		t.Fatalf("movie=%+v", a.Movie)
	}
	// A session after midnight belongs to the previous day's programme.
	if b := byID["parisleciney-91"]; b.ServiceDate != "2026-12-26" || b.Language != schedule.LanguageVOSTFR || b.Room != "Salle 2" || b.Format != schedule.Format2D {
		t.Fatalf("showtime=%+v", b)
	}
	// A silent film without duration ends after its first part at the earliest.
	if c := byID["parisleciney-92"]; c.Language != "" || c.ProviderVersion != "VERSION_MUET" || c.EndTime.Sub(c.StartTime) != 5*time.Minute || c.Movie.PosterURL != "" || c.Movie.SourceAllocineID != "" {
		t.Fatalf("showtime=%+v", c)
	}
}

// apiGetter records the API hosts the catalogs are read from.
type apiGetter struct {
	fakeGetter
	apis map[string]int
}

func (g apiGetter) Catalog(ctx context.Context, api, kind, token string) ([]byte, error) {
	g.apis[api]++
	return g.fakeGetter.Catalog(ctx, api, kind, token)
}

// The site of a cinema whose operator runs several names their shared API.
// Identities and booking links keep the name of the cinema.
func TestSyncReadsTheAPINamedBySite(t *testing.T) {
	for site, want := range map[string]string{
		testSite: "parisleciney",
		testSite + `<meta name="cinemaid" content="parisleciney">`: "parisleciney",
		testSite + `<meta name="cinemaid" content="circuit">`:      "circuit",
	} {
		g := apiGetter{testGetter(), map[string]int{}}
		g.fakeGetter["parisleciney"] = site
		data, _, err := Sync(t.Context(), g, testSyncOptions())
		if err != nil {
			t.Fatalf("%s err=%v", want, err)
		}
		if len(g.apis) != 1 || g.apis[want] != 4 {
			t.Fatalf("want=%s apis=%v", want, g.apis)
		}
		if err := schedule.ValidateDataset(data, true); err != nil {
			t.Fatal(err)
		}
		if th, s := data.Theaters[0], data.Showtimes[0]; th.ID != "cinedigital-parisleciney" || !strings.HasPrefix(s.ProviderShowingID, "parisleciney-") || !strings.HasPrefix(s.BookingURL, "https://parisleciney.cine.boutique/") {
			t.Fatalf("theater=%+v showtime=%+v", th, s)
		}
	}
}

func TestSyncRejectsUnrecognizedCatalogs(t *testing.T) {
	for name, change := range map[string]func(fakeGetter){
		"no token":         func(g fakeGetter) { g["parisleciney"] = "<html></html>" },
		"two tokens":       func(g fakeGetter) { g["parisleciney"] = testSite + `<meta name="api_token" content="another-token">` },
		"shows object":     func(g fakeGetter) { g["shows"] = `{"error":"x"}` },
		"shows null":       func(g fakeGetter) { g["shows"] = `null` },
		"repeated session": func(g fakeGetter) { g["shows"] = strings.Replace(testShows, `"id":91`, `"id":90`, 1) },
		"two APIs": func(g fakeGetter) {
			g["parisleciney"] = testSite + `<meta name="cinemaid" content="circuit"><meta name="cinemaid" content="autre">`
		},
		"API elsewhere": func(g fakeGetter) {
			g["parisleciney"] = testSite + `<meta name="cinemaid" content="evil.example/x">`
		},
		"foreign session": func(g fakeGetter) {
			g["shows"] = strings.Replace(testShows, `"cinemaid":"parisleciney"`, `"cinemaid":"autre"`, 1)
		},
		"film without id": func(g fakeGetter) { g["media"] = `[{"title":"X"}]` },
	} {
		g := testGetter()
		change(g)
		_, _, err := Sync(t.Context(), g, testSyncOptions())
		var failed *schedule.SourceError
		if !errors.Is(err, ErrShape) || !errors.As(err, &failed) || failed.Key != "parisleciney" {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	options := testSyncOptions()
	options.Sources = nil
	if _, _, err := Sync(t.Context(), testGetter(), options); !errors.Is(err, ErrNoSources) {
		t.Fatalf("no source err=%v", err)
	}
	for name, change := range map[string]func(*Source){
		"cinema": func(s *Source) { s.Cinema = "Paris" }, "name": func(s *Source) { s.Name = " " }, "address": func(s *Source) { s.Address = "" },
		"postal code": func(s *Source) { s.PostalCode = "7501" }, "city": func(s *Source) { s.City = "" },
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
}

// A single-screen cinema does not name its room.
func TestSyncOmitsOnlyRoom(t *testing.T) {
	g := testGetter()
	g["screens"] = `[{"id":1,"screenlabel":"Salle unique","screennumber":1}]`
	data, _, err := Sync(t.Context(), g, testSyncOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range data.Showtimes {
		if s.Room != "" {
			t.Fatalf("room=%q", s.Room)
		}
	}
}
