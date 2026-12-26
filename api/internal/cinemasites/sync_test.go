package cinemasites

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const (
	cosmographWeek = "https://www.american-cosmograph.fr/component/progseances/?view=seances&week="
	lePalaceIndex  = "https://www.cinema-lepalace.com/films"
	emptyWeek      = `<div class="progseances-weeknav"></div>`
)

// fakeSite answers the pages it holds, and 404 for the others.
type fakeSite map[string]string

func (s fakeSite) Page(_ context.Context, url string) ([]byte, error) {
	body, ok := s[url]
	if !ok {
		return nil, &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: http.StatusNotFound}
	}
	if body == "down" {
		return nil, &syncproxy.RequestError{Kind: syncproxy.FailureServer, StatusCode: http.StatusBadGateway}
	}
	return []byte(body), nil
}
func (fakeSite) RequestCount() int { return 7 }

func cosmographSession(slug, title, start, end, runtime, room, tag string) string {
	if tag != "" {
		tag = `<span class="filmTag"><img src="/images/icons/X.png" alt="` + tag + `"> ` + tag + `</span>`
	}
	return fmt.Sprintf(`<li class="progseances-thumb heureReady"><div class="progseances-thumb-inner"><p class="horaire_debut"><span></span> Début du film : <strong>%s</strong></p>
<h3 class="filmTitle"><a href="/%s.html">%s</a></h3><div class="filmTags">%s</div>
<div class="horaire"><div><span></span> Fin de séance : %s</div><div><span></span> Durée : %s</div><div><span></span> %s</div><a href="/%s.html"></a></div></div></li>`, start, slug, title, tag, end, runtime, room, slug)
}

func cosmographDay(date string, sessions ...string) string {
	return emptyWeek + `<div class="progseances-daypane" id="day-` + date + `"><ul>` + strings.Join(sessions, "") + `</ul></div>`
}

func cosmographPage(version, director, year string) string {
	return `<h1><span class="fc_item_title">TITRE</span></h1>
<div class="flexi element field_anneesortie"><span class="flexi label field_anneesortie">Année</span><div class="flexi value field_anneesortie"><div>` + year + `</div></div></div>
<div class="flexi element field_languediffusion"><div class="flexi value field_languediffusion"> ` + version + ` </div></div>
<div class="flexi element field_realisateur"><span class="flexi label field_realisateur">Un film de</span><div class="flexi value field_realisateur"><div>` + director + `</div></div></div>`
}

func lePalacePage(title string, days map[string][]string) string {
	var b strings.Builder
	b.WriteString(`<meta property="og:title" content="` + title + ` - Cinéma le Palace Martigues"><main>
<div><div>Sortie : 16/12/2026, Tout public</div><div>USA / Aventure <span><span class="icon-access_time"></span>2h20</span></div><div>Réalisé par Joe Russo, Anthony Russo</div></div>
<div>Un début...</div><div x-data="{ show: false }"><div x-show="show"><div class="text-white">Un début et une fin.</div></div></div>`)
	for _, day := range slices.Sorted(maps.Keys(days)) {
		b.WriteString(`<div x-show="selected === '` + day + `'">` + strings.Join(days[day], "") + `</div>`)
	}
	return b.String() + `</main>`
}

func lePalaceLink(id, clock, version string) string {
	return `<a href="https://www.cinema-lepalace.com/reservation/` + id + `"><div class="text-xl/normal">` + clock + `</div><div class="text-sm/normal"> ` + version + ` </div></a>`
}

func site() fakeSite {
	return fakeSite{
		cosmographWeek + "2026-12-23": cosmographDay("2026-12-23",
			cosmographSession("la-bola-negra", "LA BOLA NEGRA", "12h10", "14h52", "2h40", "salle 1", "Tarif réduit 4,50€"),
			cosmographSession("un-bon-petit-soldat", "UN BON PETIT SOLDAT", "23h30", "1h13", "1h41", "salle 3", "ST-SME"),
			cosmographSession("le-temps-des-animaux", "LE TEMPS DES ANIMAUX", "0h15", "1h41", "1h24", "salle 2", "Ciné-débat")),
		cosmographWeek + "2026-12-30": cosmographDay("2026-12-30",
			cosmographSession("la-bola-negra", "LA BOLA NEGRA", "14h00", "", "", "salle 1", "")),
		cosmographWeek + "2027-01-06":                                 emptyWeek,
		"https://www.american-cosmograph.fr/la-bola-negra.html":       cosmographPage("VOSTF", "Javier Calvo, Javier Ambrossi", "2026"),
		"https://www.american-cosmograph.fr/un-bon-petit-soldat.html": cosmographPage("", "Stéphane Brizé", "2026"),
		lePalaceIndex:                        `<a href="https://www.cinema-lepalace.com/films/avengers-doomsday">x</a><a href="https://www.cinema-lepalace.com/films/avengers-doomsday">x</a><a href="https://www.cinema-lepalace.com/films/retire">x</a><a href="https://www.cinema-lepalace.com/tarifs">x</a>`,
		lePalaceIndex + "/avengers-doomsday": lePalacePage("Avengers: Doomsday", map[string][]string{"20261223": {lePalaceLink("108569", "20:15", "VF"), lePalaceLink("108763", "20:30", "VOST, INFINITYVISION, ATMOS, 4K")}, "20261224": {lePalaceLink("108600", "11:10", "VF, 3D, INFINITYVISION, ATMOS, 4K"), lePalaceLink("108601", "14:00", "VF, 3D"), lePalaceLink("108602", "16:00", "")}}),
	}
}

var sources = []Source{
	{Cinema: schedule.CinemaSiteCosmograph, Name: "American Cosmograph", Address: "24 rue Montardy", PostalCode: "31000", City: "Toulouse"},
	{Cinema: schedule.CinemaSiteLePalace, Name: "Le Palace", Address: "Avenue Auguste Baron", PostalCode: "13500", City: "Martigues"},
}

func options(sources ...Source) SyncOptions {
	return SyncOptions{From: "2026-12-23", Now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC), Sources: sources}
}

func TestSyncReadsBothSites(t *testing.T) {
	data, summary, err := Sync(t.Context(), site(), options(sources...))
	if err != nil {
		t.Fatal(err)
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	// Le temps des animaux and Retiré have no film page.
	if summary.Cinemas != 2 || summary.Movies != 4 || summary.Showtimes != 9 || summary.FilmPageFailures != 2 || summary.Requests != 7 {
		t.Fatalf("summary=%+v", summary)
	}
	got := map[string]string{}
	for _, s := range data.Showtimes {
		got[s.ID] = fmt.Sprintf("%s %s-%s %s/%s %s %s %v %s", s.ServiceDate, s.StartTime.Format("02T15:04"), s.EndTime.Format("02T15:04"), s.Language, s.ProviderVersion, s.Format, s.Room, s.Labels, s.Movie.ProviderID)
	}
	// The session of 30 December announces neither its end nor its runtime.
	want := map[string]string{
		"cinemasites-showing-cosmograph-2026122312101":  "2026-12-23 23T12:10-23T14:52 VOSTFR/VOSTF 2D Salle 1 [] cosmograph-la-bola-negra",
		"cinemasites-showing-cosmograph-2026122323303":  "2026-12-23 23T23:30-24T01:13 VFSTF/ST-SME 2D Salle 3 [] cosmograph-un-bon-petit-soldat",
		"cinemasites-showing-cosmograph-2026122400152":  "2026-12-23 24T00:15-24T01:41 / 2D Salle 2 [debate] cosmograph-le-temps-des-animaux",
		"cinemasites-showing-cosmograph-2026123014001":  "2026-12-30 30T14:00-30T14:00 VOSTFR/VOSTF 2D Salle 1 [] cosmograph-la-bola-negra",
		"cinemasites-showing-lepalace-martigues-108569": "2026-12-23 23T20:15-23T22:35 VF/VF 2D  [] lepalace-martigues-avengers-doomsday",
		"cinemasites-showing-lepalace-martigues-108763": "2026-12-23 23T20:30-23T22:50 VOSTFR/VOST INFINITY_VISION  [] lepalace-martigues-avengers-doomsday",
		"cinemasites-showing-lepalace-martigues-108600": "2026-12-24 24T11:10-24T13:30 VF/VF INFINITY_VISION  [] lepalace-martigues-avengers-doomsday",
		"cinemasites-showing-lepalace-martigues-108601": "2026-12-24 24T14:00-24T16:20 VF/VF 3D  [] lepalace-martigues-avengers-doomsday",
		"cinemasites-showing-lepalace-martigues-108602": "2026-12-24 24T16:00-24T18:20 / 2D  [] lepalace-martigues-avengers-doomsday",
	}
	for id, value := range want {
		if got[id] != value {
			t.Errorf("%s\n got %s\nwant %s", id, got[id], value)
		}
	}
	for _, s := range data.Showtimes {
		switch s.Movie.ProviderID {
		case "cosmograph-la-bola-negra":
			if s.Movie.Title != "LA BOLA NEGRA" || !slices.Equal(s.Movie.SourceDirectors, []string{"Javier Calvo", "Javier Ambrossi"}) || s.Movie.SourceYear != 2026 || s.BookingURL != "" {
				t.Fatalf("movie=%+v", s.Movie)
			}
		case "lepalace-martigues-avengers-doomsday":
			if s.Movie.Title != "Avengers: Doomsday" || s.Movie.RuntimeMinutes != 140 || !slices.Equal(s.Movie.SourceDirectors, []string{"Joe Russo", "Anthony Russo"}) || s.Movie.Overview != "Un début et une fin." || s.BookingURL != "https://www.cinema-lepalace.com/reservation/"+strings.TrimPrefix(s.ProviderShowingID, "lepalace-martigues-") {
				t.Fatalf("movie=%+v booking=%s", s.Movie, s.BookingURL)
			}
		}
	}
}

func TestSyncRejectsUnreadableSites(t *testing.T) {
	film := lePalaceIndex + "/avengers-doomsday"
	for name, change := range map[string]func(fakeSite){
		"cosmograph week down":      func(s fakeSite) { s[cosmographWeek+"2026-12-30"] = "down" },
		"cosmograph redesign":       func(s fakeSite) { s[cosmographWeek+"2026-12-23"] = "<html>" },
		"cosmograph orphan session": func(s fakeSite) { s[cosmographWeek+"2026-12-23"] += `<li class="progseances-thumb"></li>` },
		"cosmograph time": func(s fakeSite) {
			s[cosmographWeek+"2026-12-23"] = cosmographDay("2026-12-23", cosmographSession("a", "A", "bientôt", "", "", "", ""))
		},
		"le palace index":          func(s fakeSite) { s[lePalaceIndex] = "<html>" },
		"le palace film down":      func(s fakeSite) { s[film] = "down" },
		"le palace title":          func(s fakeSite) { s[film] = "<html>" },
		"le palace orphan session": func(s fakeSite) { s[film] += lePalaceLink("1", "20:00", "VF") },
		"le palace time": func(s fakeSite) {
			s[film] = lePalacePage("A", map[string][]string{"20261223": {lePalaceLink("1", "complet", "VF")}})
		},
	} {
		pages := site()
		change(pages)
		data, _, err := Sync(t.Context(), pages, options(sources...))
		cinema, _, _ := strings.Cut(strings.Replace(name, "le palace", "lepalace", 1), " ")
		var failed *schedule.SourceError
		if !errors.As(err, &failed) || !strings.Contains(failed.Key, cinema) || len(data.Showtimes) != 0 {
			t.Errorf("%s accepted or not attributed: %v", name, err)
		}
	}
}

func TestSyncRejectsSources(t *testing.T) {
	if _, _, err := Sync(t.Context(), site(), options()); !errors.Is(err, ErrNoSources) {
		t.Fatalf("err=%v", err)
	}
	unknown, nameless := sources[0], sources[0]
	unknown.Cinema, nameless.Name = "autre", ""
	for name, list := range map[string][]Source{"unknown": {unknown}, "nameless": {nameless}, "twice": {sources[0], sources[0]}} {
		if _, _, err := Sync(t.Context(), site(), options(list...)); !errors.Is(err, ErrShape) {
			t.Fatalf("%s err=%v", name, err)
		}
	}
}

func TestFilmID(t *testing.T) {
	if id := filmID("la-bola-negra"); id != "la-bola-negra" {
		t.Fatal(id)
	}
	for _, slug := range []string{"Film_A", "a--b", strings.Repeat("a", 81)} {
		if id := filmID(slug); len(id) != 32 || !schedule.ValidCinemaSiteFilm(id) {
			t.Fatalf("%s: %s", slug, id)
		}
	}
}
