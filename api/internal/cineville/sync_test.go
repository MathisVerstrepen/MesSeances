package cineville

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

// Synthetic fixtures describe only the public source schema, not captured documents.
func fixtureCinema() cinema {
	return cinema{ID: "639", Route: "katorzaquimper", Name: "Katorza", City: "Quimper", Postal: "29000"}
}
func fixtureFilm(id scalar) film {
	return film{Visa: id, Title: "Source title", Metadata: json.RawMessage(`[{"titre":"Metadata title","duree":"1h33","affichette":"safe-1.jpg","synopsis":"Summary","genreprincipal":"Drame","datedesortie":"2026-09-09"}]`), Dates: []programDate{{Date: "20260914", Showtimes: []session{{Cinema: "639", ID: "1", Bordereau: "9", Room: "4", Time: "00:15", Version: "VF", Subtitles: "0", Relief: "2D", Attributes: ""}}}}}
}
func fixturePage(c cinema) pageProps {
	f := fixtureFilm("167934")
	f.Dates[0].Showtimes[0].Cinema = c.ID
	return pageProps{Cinemas: []cinema{c}, CinemaID: c.ID, Program: []film{f}, Events: []film{}, Attributes: []json.RawMessage{}}
}
func jsonBytes(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func bootstrapBytes(t *testing.T, build string, catalog []cinema) []byte {
	t.Helper()
	b := jsonBytes(t, map[string]any{"buildId": build, "props": map[string]any{"pageProps": map[string]any{"cinemas": catalog}}})
	return []byte(`<html><script id="__NEXT_DATA__" type="application/json">` + string(b) + `</script></html>`)
}

type fixtureFetcher struct {
	t       *testing.T
	builds  []string
	catalog []cinema
	pages   map[string]pageProps
	calls   []string
	fail    func(build, route string) error
}

func (f *fixtureFetcher) Fetch(context.Context) ([]byte, error) {
	i := 0
	for _, call := range f.calls {
		if call == "bootstrap" {
			i++
		}
	}
	f.calls = append(f.calls, "bootstrap")
	if i >= len(f.builds) {
		f.t.Fatal("unbounded bootstrap refresh")
	}
	return bootstrapBytes(f.t, f.builds[i], f.catalog), nil
}
func (f *fixtureFetcher) FetchCinema(_ context.Context, build, route string) ([]byte, error) {
	f.calls = append(f.calls, build+":"+route)
	if f.fail != nil {
		if err := f.fail(build, route); err != nil {
			return nil, err
		}
	}
	p, ok := f.pages[route]
	if !ok {
		f.t.Fatal("unknown data route")
	}
	// Real Next.js pages serialize calendar dates as numbers, not strings.
	return numericFixtureDates.ReplaceAll(jsonBytes(f.t, map[string]any{"pageProps": p}), []byte(`"date":$1`)), nil
}

var numericFixtureDates = regexp.MustCompile(`"date":"([0-9]{8})"`)

func (f *fixtureFetcher) RequestCount() int { return len(f.calls) }
func fixtureOptions() SyncOptions {
	return SyncOptions{From: "2026-09-14", Now: time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)}
}
func singleFetcher(t *testing.T, page pageProps) *fixtureFetcher {
	t.Helper()
	c := fixtureCinema()
	return &fixtureFetcher{t: t, builds: []string{"build-1"}, catalog: []cinema{c}, pages: map[string]pageProps{c.Route: page}}
}

func alternateVADFilm() map[string]any {
	return map[string]any{
		"visa": nil, "num_visa": "alternate-visa", "idfilm_cotecine": "",
		"titre_cotecine": "", "movie_data": "synthetic-private-body", "version": "VF", "relief": "2D",
		"dates": []any{map[string]any{"date": "20270914", "showtimes": []any{map[string]any{
			"date": "20270914", "heure": "20:00", "places_en_vente_vad": nil, "places_vad_restantes": 0,
		}}}},
	}
}

func unavailableVADFilm() map[string]any {
	return map[string]any{
		"num_visa": 0, "idfilm_cotecine": nil, "titre_cotecine": "Unavailable event",
		"movie_data": map[string]any{"result": false},
		"dates": []any{map[string]any{"date": 20270914, "showtimes": []any{map[string]any{
			"id_cinema": 639, "id_seance": 0, "id_bordereau": 9,
			"places_en_vente_vad": 0, "places_vad_restantes": -1,
		}}}},
	}
}

func TestSyncSkipsUnavailableVADPlaceholders(t *testing.T) {
	c := fixtureCinema()
	standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
	baseline, wantSummary, err := Sync(t.Context(), singleFetcher(t, fixturePage(c)), fixtureOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		number   int
		nullVisa bool
	}{{0, false}, {73, false}, {73, true}} {
		f := unavailableVADFilm()
		f["num_visa"] = variant.number
		if variant.nullVisa {
			f["visa"] = nil
		}
		raw := jsonBytes(t, f)
		var decoded film
		if json.Unmarshal(raw, &decoded) != nil || !decoded.alternateVAD || decoded.Visa != "" || decoded.Dates != nil || decoded.Metadata != nil {
			t.Fatal("placeholder retained film/session data")
		}
		for _, placement := range []string{"program", "events", "both"} {
			program, events := []json.RawMessage{standard}, []json.RawMessage{}
			if placement != "events" {
				program = append(program, raw)
			}
			if placement != "program" {
				events = append(events, raw)
			}
			page := wireProgramPage(t, c, program, events)
			data, summary, err := Sync(t.Context(), wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page}), fixtureOptions())
			if err != nil || !reflect.DeepEqual(data, baseline) || summary != wantSummary {
				t.Fatalf("placeholder changed valid sessions: summary=%+v err=%v", summary, err)
			}
		}
		page := wireProgramPage(t, c, []json.RawMessage{raw}, []json.RawMessage{})
		data, _, err := Sync(t.Context(), wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page}), fixtureOptions())
		if !errors.Is(err, schedule.ErrDatasetValidation) || !reflect.DeepEqual(data, schedule.Dataset{}) {
			t.Fatal("placeholder-only snapshot accepted")
		}
	}
}

func TestSyncRejectsUnavailableVADLookalikes(t *testing.T) {
	for _, scope := range []string{"film", "session"} {
		fields := map[string][]string{
			"visa": {`0`, `73`, `""`}, "num_visa": {`"0"`, `1.5`, `1e3`, `null`, `omitted`},
			"idfilm_cotecine": {`""`, `"film"`, `0`, `omitted`}, "dates": {`null`, `omitted`},
		}
		if scope == "session" {
			fields = map[string][]string{
				"id_seance": {`"0"`, `1`, `null`, `omitted`}, "salle": {`""`, `null`, `1`},
				"places_en_vente_vad": {`"0"`, `1`, `null`, `omitted`}, "places_vad_restantes": {`omitted`},
			}
		}
		for key, values := range fields {
			for _, value := range values {
				t.Run(scope+"/"+key+"/"+value, func(t *testing.T) {
					f := unavailableVADFilm()
					target := f
					if scope == "session" {
						target = f["dates"].([]any)[0].(map[string]any)["showtimes"].([]any)[0].(map[string]any)
					}
					if value == "omitted" {
						delete(target, key)
					} else {
						target[key] = json.RawMessage(value)
					}
					raw := jsonBytes(t, f)
					var decoded film
					_ = json.Unmarshal(raw, &decoded)
					if decoded.alternateVAD {
						t.Fatal("lookalike bypassed session validation")
					}
					c := fixtureCinema()
					standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
					page := wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{raw})
					data, _, err := Sync(t.Context(), wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page}), fixtureOptions())
					if err == nil || !reflect.DeepEqual(data, schedule.Dataset{}) {
						t.Fatal("malformed placeholder published a partial snapshot")
					}
				})
			}
		}
	}
}

func wireProgramPage(t *testing.T, c cinema, program, events []json.RawMessage) []byte {
	t.Helper()
	return jsonBytes(t, map[string]any{"pageProps": map[string]any{
		"cines": []cinema{c}, "cinemaId": c.ID, "prog": program, "progWithEvents": events, "attributs": []any{},
	}})
}

func wireProgramClient(t *testing.T, catalog []cinema, pages map[string][]byte) *Client {
	t.Helper()
	return testClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == BootstrapURL {
			return response(http.StatusOK, "text/html", string(bootstrapBytes(t, "build-1", catalog))), nil
		}
		for route, body := range pages {
			if r.URL.Path == "/_next/data/build-1/programmes/"+route+".json" {
				return response(http.StatusOK, "application/json", string(body)), nil
			}
		}
		t.Fatalf("unexpected program request: %s", r.URL.Path)
		return nil, nil
	})
}

func TestSyncSkipsAlternateVADFilms(t *testing.T) {
	c := fixtureCinema()
	c2 := c
	c2.ID, c2.Route = "707", "laval"
	catalog := []cinema{c, c2}
	standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
	empty := []json.RawMessage{}
	baselinePages := map[string][]byte{
		c.Route:  wireProgramPage(t, c, []json.RawMessage{standard}, empty),
		c2.Route: wireProgramPage(t, c2, empty, empty),
	}
	baseline, wantSummary, err := Sync(t.Context(), wireProgramClient(t, catalog, baselinePages), fixtureOptions())
	if err != nil || wantSummary.Cinemas != 2 || wantSummary.Movies != 1 || wantSummary.Showtimes != 1 || wantSummary.Requests != 3 {
		t.Fatalf("baseline summary=%+v err=%v", wantSummary, err)
	}
	for _, omitVisa := range []bool{false, true} {
		for _, placement := range []string{"program", "events", "both"} {
			t.Run(fmt.Sprintf("omitted=%t/%s", omitVisa, placement), func(t *testing.T) {
				vad := alternateVADFilm()
				if omitVisa {
					delete(vad, "visa")
				}
				raw := json.RawMessage(jsonBytes(t, vad))
				program, events := []json.RawMessage{standard}, empty
				if placement != "events" {
					program = append(program, raw)
				}
				if placement != "program" {
					events = append(events, raw)
				}
				pages := map[string][]byte{
					c.Route:  wireProgramPage(t, c, program, events),
					c2.Route: wireProgramPage(t, c2, []json.RawMessage{raw}, empty),
				}
				client := wireProgramClient(t, catalog, pages)
				data, summary, err := Sync(t.Context(), client, fixtureOptions())
				if err != nil || !reflect.DeepEqual(data, baseline) || summary != wantSummary || client.RequestCount() != 3 {
					t.Fatalf("alternate film changed standard dataset: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
				}
				if err := schedule.ValidateDataset(data, true); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestSyncRejectsAllAlternateVADFilms(t *testing.T) {
	c := fixtureCinema()
	raw := json.RawMessage(jsonBytes(t, alternateVADFilm()))
	client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: wireProgramPage(t, c, []json.RawMessage{raw}, []json.RawMessage{raw})})
	data, summary, err := Sync(t.Context(), client, fixtureOptions())
	if !errors.Is(err, schedule.ErrDatasetValidation) || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != 2 {
		t.Fatalf("all-VAD dataset: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
	}
}

func TestSyncRejectsAlternateVADLookalikes(t *testing.T) {
	for _, test := range alternateVADBoundaryCases(t) {
		t.Run(test.name, func(t *testing.T) {
			c := fixtureCinema()
			standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
			page := wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{test.raw})
			client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != syncproxy.FailureInvalidJSON || re.StatusCode != 0 {
				t.Fatalf("lookalike classification: %v", err)
			}
			wantRequests := 2
			if test.decodeError {
				wantRequests = 4
			}
			if !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != wantRequests {
				t.Fatalf("partial dataset or unexpected retry: requests=%d want=%d", client.RequestCount(), wantRequests)
			}
			if strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
				t.Fatal("payload error retained provider data")
			}
		})
	}
}

func eventWithShowtimes(t *testing.T, raw string, includeSibling bool) json.RawMessage {
	t.Helper()
	f := fixtureFilm("-73")
	f.Dates[0].Showtimes[0].ID = "2"
	dates := []any{map[string]any{"date": 20270914, "showtimes": json.RawMessage(raw)}}
	if includeSibling {
		dates = append(dates, f.Dates[0])
	}
	return jsonBytes(t, map[string]any{"visa": f.Visa, "titre_cotecine": f.Title, "movie_data": f.Metadata, "dates": dates})
}

func TestSyncShowtimesSentinelPreservesSiblingDate(t *testing.T) {
	c := fixtureCinema()
	standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
	event := fixtureFilm("-73")
	event.Dates[0].Showtimes[0].ID = "2"
	baselinePage := wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{jsonBytes(t, event)})
	baseline, wantSummary, err := Sync(t.Context(), wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: baselinePage}), fixtureOptions())
	if err != nil || wantSummary.Showtimes != 2 || wantSummary.Movies != 2 {
		t.Fatalf("baseline summary=%+v err=%v", wantSummary, err)
	}
	for _, placement := range []string{"program", "events"} {
		t.Run(placement, func(t *testing.T) {
			mixed := eventWithShowtimes(t, `{"result":false,"message":"synthetic-private-body"}`, true)
			program, events := []json.RawMessage{standard}, []json.RawMessage{}
			if placement == "events" {
				events = append(events, mixed)
			} else {
				program = append(program, mixed)
			}
			page := wireProgramPage(t, c, program, events)
			client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			if err != nil || !reflect.DeepEqual(data, baseline) || summary != wantSummary || client.RequestCount() != 2 {
				t.Fatalf("sentinel changed sibling sessions, dates, or window: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
			}
			if err := schedule.ValidateDataset(data, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSyncRejectsAllUnavailableShowtimes(t *testing.T) {
	c := fixtureCinema()
	event := eventWithShowtimes(t, `{"result":false,"message":"synthetic-private-body"}`, false)
	page := wireProgramPage(t, c, []json.RawMessage{}, []json.RawMessage{event})
	client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
	data, summary, err := Sync(t.Context(), client, fixtureOptions())
	if !errors.Is(err, schedule.ErrDatasetValidation) || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != 2 {
		t.Fatalf("all-unavailable dataset: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
	}
}

func TestSyncRejectsInvalidShowtimesSentinels(t *testing.T) {
	for _, raw := range invalidShowtimesValues() {
		t.Run(raw, func(t *testing.T) {
			c := fixtureCinema()
			standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
			event := eventWithShowtimes(t, raw, true)
			page := wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{event})
			client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != syncproxy.FailureInvalidJSON || re.StatusCode != 0 {
				t.Fatalf("invalid sentinel classification: %v", err)
			}
			if !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != 4 {
				t.Fatalf("partial dataset or unexpected retry: requests=%d", client.RequestCount())
			}
			if strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
				t.Fatal("payload error retained sentinel message")
			}
		})
	}
}

func filmWithDates(t *testing.T, raw string) json.RawMessage {
	t.Helper()
	f := fixtureFilm("-73")
	value := map[string]any{"visa": f.Visa, "titre_cotecine": f.Title, "movie_data": f.Metadata}
	if raw != "omitted" {
		value["dates"] = json.RawMessage(raw)
	}
	return jsonBytes(t, value)
}

func TestSyncDatesSentinelPreservesNormalFilms(t *testing.T) {
	c := fixtureCinema()
	c2 := c
	c2.ID, c2.Route = "707", "laval"
	catalog := []cinema{c, c2}
	standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
	event := fixtureFilm("-693091020261")
	event.Dates[0].Date = "20270701"
	event.Dates[0].Showtimes[0].ID = "2"
	normal := json.RawMessage(jsonBytes(t, event))
	empty := []json.RawMessage{}
	baselinePages := map[string][]byte{
		c.Route:  wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{normal}),
		c2.Route: wireProgramPage(t, c2, empty, empty),
	}
	baseline, wantSummary, err := Sync(t.Context(), wireProgramClient(t, catalog, baselinePages), fixtureOptions())
	if err != nil || wantSummary.Cinemas != 2 || wantSummary.Movies != 2 || wantSummary.Showtimes != 2 || wantSummary.Requests != 3 {
		t.Fatalf("baseline summary=%+v err=%v", wantSummary, err)
	}
	for _, placement := range []string{"program", "events", "both"} {
		t.Run(placement, func(t *testing.T) {
			unavailable := filmWithDates(t, `{"result":false,"message":"synthetic-private-body"}`)
			program, events := []json.RawMessage{standard}, []json.RawMessage{normal}
			if placement != "events" {
				program = append(program, unavailable)
			}
			if placement != "program" {
				events = append(events, unavailable)
			}
			pages := map[string][]byte{
				c.Route:  wireProgramPage(t, c, program, events),
				c2.Route: wireProgramPage(t, c2, []json.RawMessage{unavailable}, []json.RawMessage{unavailable}),
			}
			client := wireProgramClient(t, catalog, pages)
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			if err != nil || !reflect.DeepEqual(data, baseline) || summary != wantSummary || client.RequestCount() != 3 {
				t.Fatalf("unavailable film changed normal dataset: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
			}
			if err := schedule.ValidateDataset(data, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSyncRejectsAllUnavailableDates(t *testing.T) {
	c := fixtureCinema()
	unavailable := filmWithDates(t, `{"result":false,"message":"synthetic-private-body"}`)
	page := wireProgramPage(t, c, []json.RawMessage{unavailable}, []json.RawMessage{unavailable})
	client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
	data, summary, err := Sync(t.Context(), client, fixtureOptions())
	if !errors.Is(err, schedule.ErrDatasetValidation) || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != 2 {
		t.Fatalf("all-unavailable dataset: summary=%+v requests=%d err=%v", summary, client.RequestCount(), err)
	}
}

func TestSyncRejectsInvalidDatesSentinels(t *testing.T) {
	for _, raw := range append(invalidShowtimesValues(), "omitted", `[null]`) {
		for _, placement := range []string{"program", "events"} {
			t.Run(placement+"/"+raw, func(t *testing.T) {
				c := fixtureCinema()
				c2 := c
				c2.ID, c2.Route = "707", "laval"
				standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
				invalid := filmWithDates(t, raw)
				program, events := []json.RawMessage{}, []json.RawMessage{}
				if placement == "program" {
					program = append(program, invalid)
				} else {
					events = append(events, invalid)
				}
				pages := map[string][]byte{
					c.Route:  wireProgramPage(t, c, []json.RawMessage{standard}, []json.RawMessage{}),
					c2.Route: wireProgramPage(t, c2, program, events),
				}
				client := wireProgramClient(t, []cinema{c, c2}, pages)
				data, summary, err := Sync(t.Context(), client, fixtureOptions())
				var re *syncproxy.RequestError
				if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != syncproxy.FailureInvalidJSON || re.StatusCode != 0 {
					t.Fatalf("invalid dates classification: %v", err)
				}
				wantRequests := 6
				if raw == "omitted" || raw == `[null]` {
					wantRequests = 3
				}
				if !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || client.RequestCount() != wantRequests {
					t.Fatalf("partial dataset or unexpected retry: requests=%d want=%d", client.RequestCount(), wantRequests)
				}
				if strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
					t.Fatal("payload error retained sentinel message")
				}
			})
		}
	}
}

func TestSyncInfinityVisionSessionIsolation(t *testing.T) {
	p := fixturePage(fixtureCinema())
	p.Attributes = []json.RawMessage{json.RawMessage(`{"id_attribut":10008,"nom":"Infinity Vision"}`)}
	one := p.Program[0].Dates[0].Showtimes[0]
	one.Attributes = "21,10008"
	two := one
	two.ID, two.Attributes = "2", ""
	p.Program[0].Title = "Infinity Vision"
	p.Program[0].Dates[0].Showtimes = []session{one, two}
	event := fixtureFilm("-73")
	event.Title = "Infinity Vision"
	event.Dates[0].Showtimes[0].ID = "3"
	p.Events = []film{event}
	data, _, err := Sync(t.Context(), singleFetcher(t, p), fixtureOptions())
	if err != nil || len(data.Showtimes) != 3 {
		t.Fatal(data, err)
	}
	for _, showing := range data.Showtimes {
		want := schedule.Format2D
		if showing.ProviderShowingID == "639-1" {
			want = schedule.FormatInfinityVision
		}
		if showing.Format != want || showing.Room != "4" || showing.Language != schedule.LanguageVF || !showing.EndTime.Equal(showing.StartTime) {
			t.Fatal(showing)
		}
	}
}

// Cinemas reuse the same attribute ids for different names.
func TestSyncReadsLabelsFromTheNamesOfEachCinema(t *testing.T) {
	for _, test := range []struct {
		names []json.RawMessage
		want  []schedule.SessionLabel
	}{
		{[]json.RawMessage{json.RawMessage(`{"id_attribut":53,"nom":"cinedebat"}`), json.RawMessage(`{"id_attribut":54,"nom":"cultissime"}`)}, []schedule.SessionLabel{schedule.LabelDebate, schedule.SelectionCultissime}},
		{[]json.RawMessage{json.RawMessage(`{"id_attribut":53,"nom":"cinedebat"}`), json.RawMessage(`{"id_attribut":54,"nom":"AVPEquipe"}`)}, []schedule.SessionLabel{schedule.LabelFilmTeam}},
		{[]json.RawMessage{json.RawMessage(`{"id_attribut":53,"nom":"bambino"}`), json.RawMessage(`{"id_attribut":55,"nom":"cineclub"}`)}, []schedule.SessionLabel{schedule.SelectionBambino}},
		{[]json.RawMessage{json.RawMessage(`{"id_attribut":53,"nom":"Je decouvre le cinema"}`), json.RawMessage(`{"id_attribut":54,"nom":"laser"}`)}, []schedule.SessionLabel{schedule.SelectionJeDecouvreLeCinema}},
		{[]json.RawMessage{json.RawMessage(`"unreadable"`), json.RawMessage(`{"id_attribut":53,"nom":12}`)}, nil},
	} {
		p := fixturePage(fixtureCinema())
		p.Attributes = test.names
		p.Program[0].Dates[0].Showtimes[0].Attributes = "53,54"
		// The same session listed again with other attributes stays accepted.
		repeated := p.Program[0]
		repeated.Dates = slices.Clone(repeated.Dates)
		again := p.Program[0].Dates[0].Showtimes[0]
		again.Attributes = ""
		repeated.Dates[0].Showtimes = []session{again}
		p.Events = []film{repeated}
		data, _, err := Sync(t.Context(), singleFetcher(t, p), fixtureOptions())
		if err != nil || len(data.Showtimes) != 1 {
			t.Fatalf("showtimes=%d err=%v", len(data.Showtimes), err)
		}
		if got := data.Showtimes[0].Labels; !slices.Equal(got, test.want) {
			t.Errorf("labels=%v want=%v", got, test.want)
		}
	}
}

func TestSyncNormalizesPostalCode(t *testing.T) {
	for _, test := range []struct {
		name, postal, want string
	}{
		{name: "normal", postal: "29600", want: "29600"},
		{name: "internal space", postal: "29 600", want: "29600"},
		{name: "ASCII whitespace", postal: " \t29\n600\r ", want: "29600"},
		{name: "nonbreaking space", postal: "29\u00a0600", want: "29600"},
		{name: "narrow nonbreaking space", postal: "29\u202f600", want: "29600"},
		{name: "leading zero", postal: "01 000", want: "01000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := fixtureCinema()
			c.Postal = test.postal
			fetcher := &fixtureFetcher{t: t, builds: []string{"build-1"}, catalog: []cinema{c}, pages: map[string]pageProps{c.Route: fixturePage(c)}}
			data, summary, err := Sync(t.Context(), fetcher, fixtureOptions())
			if err != nil {
				t.Fatal(err)
			}
			if len(data.Theaters) != 1 || data.Theaters[0].PostalCode != test.want || summary.Cinemas != 1 || summary.Requests != 2 {
				t.Fatalf("theaters=%+v summary=%+v", data.Theaters, summary)
			}
		})
	}
}

func TestSyncBareRuntimePreservesMovieAndSessions(t *testing.T) {
	for _, placement := range []string{"program", "events", "both"} {
		t.Run(placement, func(t *testing.T) {
			c := fixtureCinema()
			standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
			bare := fixtureFilm("158327")
			bare.Metadata = json.RawMessage(`[{"titre":"Bare runtime film","duree":"45"}]`)
			bare.Dates[0].Date = "20270126"
			bare.Dates[0].Showtimes[0].ID = "2"
			raw := json.RawMessage(jsonBytes(t, bare))
			program, events := []json.RawMessage{standard}, []json.RawMessage{}
			if placement != "events" {
				program = append(program, raw)
			}
			if placement != "program" {
				events = append(events, raw)
			}
			page := wireProgramPage(t, c, program, events)
			client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			if err != nil || summary.Cinemas != 1 || summary.Movies != 2 || summary.Showtimes != 2 || summary.Requests != 2 || client.RequestCount() != 2 || len(data.Showtimes) != 2 || data.Window.Through != "2027-01-26" {
				t.Fatalf("bare runtime sync: summary=%+v err=%v", summary, err)
			}
			retained := map[string]bool{}
			for _, showing := range data.Showtimes {
				retained[showing.Movie.ProviderID] = true
				if !showing.EndTime.Equal(showing.StartTime) || showing.FirstPartDurationMinutes != 0 {
					t.Fatal("unknown source end changed")
				}
				if showing.Movie.ProviderID == "158327" && (showing.Movie.RuntimeMinutes != 45 || showing.Movie.Title != bare.Title || showing.ProviderShowingID != "639-2" || showing.ServiceDate != "2027-01-26") {
					t.Fatalf("bare runtime movie/session changed: %+v", showing)
				}
				if showing.Movie.ProviderID == "167934" && (showing.Movie.RuntimeMinutes != 93 || showing.ProviderShowingID != "639-1") {
					t.Fatal("standard movie/session changed")
				}
			}
			if !retained["158327"] || !retained["167934"] {
				t.Fatal("valid movie/session lost")
			}
			if err := schedule.ValidateDataset(data, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSyncUnknownRuntimePreservesMovieAndSessions(t *testing.T) {
	for _, placement := range []string{"program", "events", "both"} {
		t.Run(placement, func(t *testing.T) {
			c := fixtureCinema()
			standard := json.RawMessage(jsonBytes(t, fixtureFilm("167934")))
			unknown := fixtureFilm("158327")
			unknown.Metadata = json.RawMessage(`[{"titre":"Unknown runtime film","duree":"NC"}]`)
			unknown.Dates[0].Showtimes[0].ID = "2"
			raw := json.RawMessage(jsonBytes(t, unknown))
			program, events := []json.RawMessage{standard}, []json.RawMessage{}
			if placement != "events" {
				program = append(program, raw)
			}
			if placement != "program" {
				events = append(events, raw)
			}
			page := wireProgramPage(t, c, program, events)
			client := wireProgramClient(t, []cinema{c}, map[string][]byte{c.Route: page})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			if err != nil || summary.Cinemas != 1 || summary.Movies != 2 || summary.Showtimes != 2 || summary.Requests != 2 || client.RequestCount() != 2 || len(data.Showtimes) != 2 {
				t.Fatalf("unknown runtime sync: summary=%+v err=%v", summary, err)
			}
			found := false
			for _, showing := range data.Showtimes {
				if !showing.EndTime.Equal(showing.StartTime) {
					t.Fatal("unknown end time changed")
				}
				if showing.Movie.ProviderID == "158327" {
					found = true
					if showing.Movie.RuntimeMinutes != 0 || showing.Movie.Title != unknown.Title || showing.ProviderShowingID != "639-2" {
						t.Fatalf("unknown runtime movie/session changed: %+v", showing)
					}
				}
			}
			if !found {
				t.Fatal("unknown runtime movie/session lost")
			}
			if err := schedule.ValidateDataset(data, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSyncUnionMetadataAndUnknownEnds(t *testing.T) {
	c := fixtureCinema()
	p := fixturePage(c)
	duplicate := fixtureFilm("167934")
	duplicate.Metadata = json.RawMessage(`{"result":false,"message":"synthetic private sentinel"}`)
	p.Program[0].Metadata = json.RawMessage(`[]`)
	known := fixtureFilm("167934")
	known.Dates[0].Date = "20261201"
	known.Dates[0].Showtimes[0].ID = "2"
	event := fixtureFilm("-693091020261")
	event.Metadata = duplicate.Metadata
	event.Title = "Future event"
	event.Dates[0].Date = "20270701"
	event.Dates[0].Showtimes[0].ID = "3"
	past := fixtureFilm("2714300920262")
	past.Dates[0].Date = "20260913"
	past.Dates[0].Showtimes[0].ID = "4"
	p.Events = []film{duplicate, known, event, past, {Dates: []programDate{}}}
	fetcher := singleFetcher(t, p)
	d, summary, err := Sync(t.Context(), fetcher, fixtureOptions())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Cinemas != 1 || summary.Movies != 2 || summary.Showtimes != 3 || summary.Requests != 2 || d.Window.Through != "2027-07-01" {
		t.Fatalf("summary=%+v window=%+v", summary, d.Window)
	}
	if strings.Join(d.Theaters[0].AvailableDates, ",") != "2026-09-14,2026-12-01,2027-07-01" || d.Theaters[0].Address != "" {
		t.Fatal("dates/address")
	}
	for _, s := range d.Showtimes {
		if !s.EndTime.Equal(s.StartTime) || s.FirstPartDurationMinutes != 0 || s.Room != "4" || s.Movie.Title == "Metadata title" {
			t.Fatal("source contract")
		}
		if s.Movie.ProviderID == "167934" && (s.Movie.RuntimeMinutes != 93 || s.Movie.PosterURL != schedule.CinevillePosterPrefix+"safe-1.jpg" || s.Movie.Overview != "Summary" || s.Movie.ReleaseDate != "2026-09-09") {
			t.Fatal("metadata merge")
		}
	}
	first := d.Showtimes[0]
	if first.ServiceDate != "2026-09-14" || first.StartTime.Format(time.RFC3339) != "2026-09-14T00:15:00+02:00" || d.Showtimes[1].StartTime.Format(time.RFC3339) != "2026-12-01T00:15:00+01:00" || first.BookingURL != "https://www.cineville.fr/vad/639/1/9" {
		t.Fatal("calendar date/offset/booking")
	}
	if d.Showtimes[2].Movie.Slug != "cineville-film--693091020261" || d.Showtimes[2].Movie.RuntimeMinutes != 0 || d.Showtimes[2].Movie.PosterURL != "" {
		t.Fatal("event gaps")
	}
}

func TestSyncMetadataObjectsInBothProgramArrays(t *testing.T) {
	p := fixturePage(fixtureCinema())
	event := fixtureFilm("-73")
	event.Dates[0].Showtimes[0].ID = "2"
	p.Events = []film{event}
	want, wantSummary, err := Sync(t.Context(), singleFetcher(t, p), fixtureOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, placement := range []string{"program", "events", "both"} {
		t.Run(placement, func(t *testing.T) {
			// Copy both slices so each case starts with the legacy wire shape.
			mixed := p
			mixed.Program, mixed.Events = append([]film(nil), p.Program...), append([]film(nil), p.Events...)
			for _, films := range [][]film{mixed.Program, mixed.Events} {
				if placement == "program" && films[0].Visa == "-73" || placement == "events" && films[0].Visa != "-73" {
					continue
				}
				var entries []json.RawMessage
				if err := json.Unmarshal(films[0].Metadata, &entries); err != nil {
					t.Fatal(err)
				}
				films[0].Metadata = entries[0]
			}
			got, summary, err := Sync(t.Context(), singleFetcher(t, mixed), fixtureOptions())
			if err != nil || !reflect.DeepEqual(got, want) || summary != wantSummary {
				t.Fatalf("mixed metadata changed dataset: summary=%+v err=%v", summary, err)
			}
		})
	}
}

func TestSyncDynamicCatalogAliasesAndScopedIDs(t *testing.T) {
	routes := []string{"beaupreau", "bruz", "concarneau", "darcy", "dijon", "dorlisheim", "henin", "laroche", "laval", "lorient", "katorza", "morlaix", "pontlabbe", "lespontsdece", "katorzaquimper", "quimper", "club6", "stnazaire", "stsebastien", "savenay", "tregueux", "garenne", "parclann", "vernsurseiche"}
	ids := []scalar{"4670", "4037", "697", "2704", "2714", "465", "709", "685", "707", "693", "691", "4672", "4153", "1874", "639", "695", "4673", "689", "687", "4682", "4674", "681", "683", "4099"}
	f := &fixtureFetcher{t: t, builds: []string{"current_build"}, pages: map[string]pageProps{}}
	for i, route := range routes {
		c := fixtureCinema()
		c.ID, c.Route = ids[i], route
		f.catalog = append(f.catalog, c)
		f.pages[route] = fixturePage(c)
	}
	f.catalog = append(f.catalog, cinema{ID: "4676", Route: "siege"})
	d, summary, err := Sync(t.Context(), f, fixtureOptions())
	if err != nil || len(d.Theaters) != 24 || summary.Showtimes != 24 || summary.Movies != 1 || summary.Requests != 25 {
		t.Fatalf("summary=%+v error=%v", summary, err)
	}
	seen := map[string]bool{}
	for i, s := range d.Showtimes {
		if seen[s.ID] || s.ID != "cineville-showing-"+string(ids[i])+"-1" {
			t.Fatal("scoped identity")
		}
		seen[s.ID] = true
	}
}

// Cineville publishes Vannes' postal code for Lorient only; every other code,
// and a corrected one, is kept as published.
func TestSyncCorrectsLorientPostalCode(t *testing.T) {
	for _, test := range []struct {
		id                    scalar
		published, wantPostal string
	}{
		{"693", "56000", "56100"},
		{"693", "56100", "56100"},
		{"681", "56000", "56000"},
	} {
		c := fixtureCinema()
		c.ID, c.Postal = test.id, test.published
		f := &fixtureFetcher{t: t, builds: []string{"build-1"}, catalog: []cinema{c}, pages: map[string]pageProps{c.Route: fixturePage(c)}}
		d, _, err := Sync(t.Context(), f, fixtureOptions())
		if err != nil || len(d.Theaters) != 1 || d.Theaters[0].PostalCode != test.wantPostal {
			t.Fatalf("cinema %s published %s: theaters=%+v err=%v", test.id, test.published, d.Theaters, err)
		}
	}
}

func TestSyncRefreshRestartsEntireAcquisition(t *testing.T) {
	for _, test := range []struct {
		name       string
		failure    syncproxy.RequestError
		sameBuild  bool
		persistent bool
		wantError  bool
	}{
		{name: "404 new build", failure: syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}},
		{name: "404 same build", failure: syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}, sameBuild: true, wantError: true},
		{name: "second 404", failure: syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404}, persistent: true, wantError: true},
		{name: "content type new build", failure: syncproxy.RequestError{Kind: syncproxy.FailureContentType}},
		{name: "content type same build", failure: syncproxy.RequestError{Kind: syncproxy.FailureContentType}, sameBuild: true},
		{name: "persistent content type new build", failure: syncproxy.RequestError{Kind: syncproxy.FailureContentType}, persistent: true, wantError: true},
		{name: "persistent content type same build", failure: syncproxy.RequestError{Kind: syncproxy.FailureContentType}, sameBuild: true, persistent: true, wantError: true},
		{name: "invalid JSON new build", failure: syncproxy.RequestError{Kind: syncproxy.FailureInvalidJSON}},
		{name: "invalid JSON same build", failure: syncproxy.RequestError{Kind: syncproxy.FailureInvalidJSON}, sameBuild: true},
		{name: "persistent invalid JSON new build", failure: syncproxy.RequestError{Kind: syncproxy.FailureInvalidJSON}, persistent: true, wantError: true},
		{name: "persistent invalid JSON same build", failure: syncproxy.RequestError{Kind: syncproxy.FailureInvalidJSON}, sameBuild: true, persistent: true, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := fixtureCinema()
			c2 := c
			c2.ID, c2.Route = "707", "laval"
			f := singleFetcher(t, fixturePage(c))
			f.catalog = append(f.catalog, c2)
			f.pages[c2.Route] = fixturePage(c2)
			f.builds = append(f.builds, "build-2")
			if test.sameBuild {
				f.builds[1] = "build-1"
			}
			failed := false
			f.fail = func(_, route string) error {
				if route == c2.Route && (!failed || test.persistent) {
					failed = true
					// The already acquired first page must not survive the restart.
					fresh := fixturePage(c)
					fresh.Program[0].Visa = "123"
					fresh.Program[0].Dates[0].Showtimes[0].ID = "2"
					f.pages[c.Route] = fresh
					return fmt.Errorf("synthetic-private-body: %w", &test.failure)
				}
				return nil
			}
			d, summary, err := Sync(t.Context(), f, fixtureOptions())
			wantCalls := []string{"bootstrap", "build-1:" + c.Route, "build-1:" + c2.Route, "bootstrap"}
			if !test.sameBuild || test.failure.Kind != syncproxy.FailureStatus {
				wantCalls = append(wantCalls, f.builds[1]+":"+c.Route, f.builds[1]+":"+c2.Route)
			}
			if !reflect.DeepEqual(f.calls, wantCalls) {
				t.Fatalf("calls=%v want=%v", f.calls, wantCalls)
			}
			if test.wantError {
				var re *syncproxy.RequestError
				if !errors.As(err, &re) || re.Kind != test.failure.Kind || re.StatusCode != test.failure.StatusCode || re.Operation != OperationCinema {
					t.Fatalf("err=%v", err)
				}
				if !reflect.DeepEqual(d, schedule.Dataset{}) || summary != (SyncSummary{}) || strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
					t.Fatal("partial dataset or unredacted error on refresh failure")
				}
				return
			}
			if err != nil || len(d.Showtimes) != 2 || summary.Cinemas != 2 || summary.Movies != 2 || summary.Showtimes != 2 || summary.Requests != 6 {
				t.Fatalf("summary=%+v err=%v", summary, err)
			}
			if d.Showtimes[0].ProviderShowingID != string(c.ID)+"-2" || d.Showtimes[0].Movie.ProviderID != "123" {
				t.Fatal("stale page survived restart")
			}
		})
	}
}

func TestSyncPagePayloadRecovery(t *testing.T) {
	for _, body := range []string{`{"synthetic-private-body":`, `{"pageProps":{"cinemaId":"synthetic-private-body"}}`} {
		for _, sameBuild := range []bool{false, true} {
			for _, persistent := range []bool{false, true} {
				t.Run(fmt.Sprintf("validJSON=%t/sameBuild=%t/persistent=%t", json.Valid([]byte(body)), sameBuild, persistent), func(t *testing.T) {
					c := fixtureCinema()
					c2 := c
					c2.ID, c2.Route = "707", "laval"
					freshBuild := "build-2"
					if sameBuild {
						freshBuild = "build-1"
					}
					bootstraps := 0
					var calls []string
					client := testClient(t, func(r *http.Request) (*http.Response, error) {
						if r.URL.String() == BootstrapURL {
							bootstraps++
							calls = append(calls, "bootstrap")
							build := "build-1"
							if bootstraps > 1 {
								build = freshBuild
							}
							return response(http.StatusOK, "text/html", string(bootstrapBytes(t, build, []cinema{c, c2}))), nil
						}
						calls = append(calls, r.URL.Path)
						p := fixturePage(c)
						if strings.HasSuffix(r.URL.Path, "/"+c2.Route+".json") {
							if bootstraps == 1 || persistent {
								return response(http.StatusOK, "application/json", body), nil
							}
							p = fixturePage(c2)
						} else if bootstraps > 1 {
							p.Program[0].Visa = "123"
							p.Program[0].Dates[0].Showtimes[0].ID = "2"
						}
						return response(http.StatusOK, "application/json", string(jsonBytes(t, map[string]any{"pageProps": p}))), nil
					})
					data, summary, err := Sync(t.Context(), client, fixtureOptions())
					path := func(build, route string) string { return "/_next/data/" + build + "/programmes/" + route + ".json" }
					want := []string{"bootstrap", path("build-1", c.Route), path("build-1", c2.Route), "bootstrap", path(freshBuild, c.Route), path(freshBuild, c2.Route)}
					if !reflect.DeepEqual(calls, want) || client.RequestCount() != 6 {
						t.Fatalf("unexpected recovery requests: %v", calls)
					}
					if persistent {
						var re *syncproxy.RequestError
						if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != syncproxy.FailureInvalidJSON || re.StatusCode != 0 {
							t.Fatalf("payload classification: %v", err)
						}
						if !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) || strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
							t.Fatal("partial dataset or unredacted payload error")
						}
						return
					}
					if err != nil || summary.Requests != 6 || summary.Cinemas != 2 || summary.Movies != 2 || summary.Showtimes != 2 {
						t.Fatalf("summary=%+v err=%v", summary, err)
					}
					if data.Showtimes[0].ProviderShowingID != string(c.ID)+"-2" || data.Showtimes[0].Movie.ProviderID != "123" {
						t.Fatal("stale page survived restart")
					}
				})
			}
		}
	}
}

func TestSyncPagePayloadRefreshBootstrapFailsClosed(t *testing.T) {
	bootstraps := 0
	client := testClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == BootstrapURL {
			bootstraps++
			if bootstraps == 1 {
				return response(http.StatusOK, "text/html", string(bootstrapBytes(t, "build-1", []cinema{fixtureCinema()}))), nil
			}
			return response(http.StatusOK, "text/html", "<html>synthetic-private-body</html>"), nil
		}
		return response(http.StatusOK, "application/json", `{"pageProps":null}`), nil
	})
	data, summary, err := Sync(t.Context(), client, fixtureOptions())
	var re *syncproxy.RequestError
	if !errors.As(err, &re) || re.Operation != OperationBootstrap || re.Kind != syncproxy.FailureInvalidJSON {
		t.Fatalf("refresh classification: %v", err)
	}
	if client.RequestCount() != 3 || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) {
		t.Fatal("partial dataset or unexpected retry")
	}
}

func TestSyncContentTypeRecoveryFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		media  string
		body   string
		kind   syncproxy.FailureKind
	}{
		{name: "persistent content type", status: http.StatusOK, media: "text/html", body: "<html>synthetic-private-body</html>", kind: syncproxy.FailureContentType},
		{name: "challenge", status: http.StatusOK, media: "text/html", body: "<html>cf-chl challenge-platform</html>", kind: syncproxy.FailureChallenge},
		{name: "forbidden", status: http.StatusForbidden, media: "text/html", body: "synthetic-private-body", kind: syncproxy.FailureChallenge},
		{name: "rate limited", status: http.StatusTooManyRequests, media: "text/html", body: "synthetic-private-body", kind: syncproxy.FailureChallenge},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := testClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.String() == BootstrapURL {
					return response(http.StatusOK, "text/html", string(bootstrapBytes(t, "build-1", []cinema{fixtureCinema()}))), nil
				}
				return response(test.status, test.media, test.body), nil
			})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != test.kind {
				t.Fatalf("err=%v", err)
			}
			wantRequests := 2
			if test.kind == syncproxy.FailureContentType {
				wantRequests = 10
			}
			if client.RequestCount() != wantRequests || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) {
				t.Fatal("partial dataset or unexpected retry")
			}
		})
	}
}

func TestSyncRejectsMalformedAndConflictingSessions(t *testing.T) {
	tests := map[string]func(*pageProps){
		"wrong page cinema":      func(p *pageProps) { p.CinemaID = "707" },
		"missing catalog":        func(p *pageProps) { p.Cinemas = nil },
		"wrong catalog identity": func(p *pageProps) { p.Cinemas[0].Route = "other" },
		"missing program":        func(p *pageProps) { p.Program = nil },
		"missing events":         func(p *pageProps) { p.Events = nil },
		"missing attributes":     func(p *pageProps) { p.Attributes = nil },
		"missing dates":          func(p *pageProps) { p.Program[0].Dates = nil },
		"missing sessions":       func(p *pageProps) { p.Program[0].Dates[0].Showtimes = nil },
		"empty dataset":          func(p *pageProps) { p.Program = []film{} },
		"invalid visa":           func(p *pageProps) { p.Program[0].Visa = "9223372036854775808" },
		"missing title":          func(p *pageProps) { p.Program[0].Title = ""; p.Program[0].Metadata = json.RawMessage(`[]`) },
		"metadata malformed":     func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`{"result":true}`) },
		"runtime malformed":      func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"unknown"}]`) },
		"runtime bare zero":      func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"0"}]`) },
		"runtime bare negative":  func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"-45"}]`) },
		"runtime bare malformed": func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"4 5"}]`) },
		"runtime bare overflow":  func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"2147483648"}]`) },
		"runtime bare excessive": func(p *pageProps) { p.Program[0].Metadata = json.RawMessage(`[{"duree":"153722868"}]`) },
		"wrong session cinema":   func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Cinema = "707" },
		"zero session":           func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].ID = "0" },
		"invalid bordereau":      func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Bordereau = "01" },
		"invalid room":           func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Room = "Main" },
		"invalid date":           func(p *pageProps) { p.Program[0].Dates[0].Date = "20260230" },
		"invalid time":           func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Time = "24:15" },
		"unsupported version":    func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Version = "EN" },
		"unsupported relief":     func(p *pageProps) { p.Program[0].Dates[0].Showtimes[0].Relief = "" },
		"conflicting time": func(p *pageProps) {
			f := fixtureFilm("167934")
			f.Dates[0].Showtimes[0].Time = "01:15"
			p.Events = []film{f}
		},
		"conflicting film": func(p *pageProps) { p.Events = []film{fixtureFilm("123")} },
		"conflicting room": func(p *pageProps) {
			f := fixtureFilm("167934")
			f.Dates[0].Showtimes[0].Room = "5"
			p.Events = []film{f}
		},
		"conflicting booking": func(p *pageProps) {
			f := fixtureFilm("167934")
			f.Dates[0].Showtimes[0].Bordereau = "10"
			p.Events = []film{f}
		},
		"conflicting language": func(p *pageProps) {
			f := fixtureFilm("167934")
			f.Dates[0].Showtimes[0].Version = "VO"
			p.Events = []film{f}
		},
		"conflicting format": func(p *pageProps) {
			f := fixtureFilm("167934")
			f.Dates[0].Showtimes[0].Relief = "3D"
			p.Events = []film{f}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			p := fixturePage(fixtureCinema())
			mutate(&p)
			fetcher := singleFetcher(t, p)
			wantRequests := 2
			switch name {
			case "wrong page cinema", "missing catalog", "wrong catalog identity", "missing program", "missing events", "missing attributes", "missing dates", "missing sessions":
				fetcher.builds = append(fetcher.builds, "build-1")
				wantRequests = 4
			}
			d, summary, err := Sync(t.Context(), fetcher, fixtureOptions())
			if !reflect.DeepEqual(d, schedule.Dataset{}) || summary != (SyncSummary{}) || fetcher.RequestCount() != wantRequests {
				t.Fatal("partial dataset or unexpected retry")
			}
			if name == "empty dataset" {
				var re *syncproxy.RequestError
				if !errors.Is(err, schedule.ErrDatasetValidation) || errors.As(err, &re) {
					t.Fatalf("final validation err=%v", err)
				}
				return
			}
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Operation != OperationCinema || re.Kind != syncproxy.FailureInvalidJSON || errors.Is(err, schedule.ErrDatasetValidation) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestSyncMalformedResponsesArePayloadFailures(t *testing.T) {
	for _, op := range []Operation{OperationBootstrap, OperationCinema} {
		t.Run(op.Name, func(t *testing.T) {
			client := testClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.String() == BootstrapURL {
					body := "<html>synthetic-private-body</html>"
					if op == OperationCinema {
						body = string(bootstrapBytes(t, "build-1", []cinema{fixtureCinema()}))
					}
					return response(http.StatusOK, "text/html", body), nil
				}
				return response(http.StatusOK, "application/json", `{"pageProps":{"cinemaId":"synthetic-private-body"}}`), nil
			})
			data, summary, err := Sync(t.Context(), client, fixtureOptions())
			var re *syncproxy.RequestError
			if !errors.As(err, &re) || re.Operation != op || re.Kind != syncproxy.FailureInvalidJSON || re.StatusCode != 0 || errors.Is(err, schedule.ErrDatasetValidation) {
				t.Fatalf("payload classification: %v", err)
			}
			wantRequests := 1
			if op == OperationCinema {
				wantRequests = 4
			}
			if client.RequestCount() != wantRequests || !reflect.DeepEqual(data, schedule.Dataset{}) || summary != (SyncSummary{}) {
				t.Fatal("partial dataset or unexpected retry")
			}
			if strings.Contains(err.Error(), "synthetic-private-body") || errors.Unwrap(err) != nil {
				t.Fatal("payload error retained provider data")
			}
		})
	}
}

func TestSyncCancellationAndErrorRedaction(t *testing.T) {
	f := singleFetcher(t, fixturePage(fixtureCinema()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Sync(ctx, f, fixtureOptions()); !errors.Is(err, context.Canceled) || len(f.calls) != 0 {
		t.Fatal("cancellation")
	}
	f.fail = func(string, string) error {
		return fmt.Errorf("synthetic-private-body: %w", &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: 404})
	}
	f.builds = append(f.builds, "build-1")
	if _, _, err := Sync(t.Context(), f, fixtureOptions()); err == nil || strings.Contains(err.Error(), "synthetic-private-body") {
		t.Fatal("unredacted failure")
	}
}
