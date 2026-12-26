package arinasoft

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

// fakeSites answers the pages it holds, by site then route.
type fakeSites struct {
	pages     map[string]string
	requested *[]string
}

func (s fakeSites) page(route string) ([]byte, error) {
	*s.requested = append(*s.requested, route)
	body, ok := s.pages[route]
	if !ok {
		return nil, &syncproxy.RequestError{Kind: syncproxy.FailureStatus, StatusCode: http.StatusNotFound}
	}
	return []byte(body), nil
}

func (s fakeSites) Programme(_ context.Context, website string) ([]byte, error) {
	return s.page(website)
}

func (s fakeSites) Week(_ context.Context, website, film, day string) ([]byte, error) {
	return s.page(website + " " + film + " " + day)
}
func (s fakeSites) RequestCount() int { return len(*s.requested) }

// seance is a cell session: its id, time, and version mark.
func seance(id, clock, mark, threeD string) string {
	text := "&nbsp;&nbsp;" + clock
	if mark != "" {
		text = clock + "&nbsp;(" + mark + ")"
	}
	return `<a href="login.php?first=login" class="login-window" data-seance="` + id + `" data-Type3D="` + threeD + `"><li class="time-select__item" data-time='` + clock + `'> ` + text + `</li></a><br>`
}

// table has a header row of days and one row of sessions.
func table(tag string, days []string, cells map[int]string) string {
	var head, row strings.Builder
	for i, day := range days {
		head.WriteString("<" + tag + ` class="rates__vote">` + day + "</" + tag + ">")
		row.WriteString(`<td class="rates__vote">` + cells[i] + `</td>`)
	}
	return `<table><tr class="rates">` + head.String() + `</tr><tr class="rates">` + row.String() + `</tr></table>`
}

func filmBlock(id, title, director, genre string, weeks, tables string) string {
	if genre != "" {
		genre = `<p class="movie__option"><strong>Genre: </strong>` + genre + `</p>`
	}
	return `<div class="movie altern odd-row"><div class="movie__images"><a href='film_detail.php?id_film=` + id + `'><img src="https://fr.web.img5.acsta.net/img/5d/82/` + id + `.jpg"></a></div>
<a href='film_detail.php?id_film=` + id + `' class="movie__title link--huge">` + title + `</a><p class="movie__time">1h26</p>
<p class="movie__option"><strong>Date Sortie: </strong>02 D&eacute;cembre 2026</p><p class="movie__option"><strong>R&eacute;alisateur: </strong>` + director + `</p>` + genre + `
<select name="nbweek">` + weeks + `</select><span>` + tables + `</span></div>`
}

func programmePage(films ...string) string {
	// The basket script of every page also names data-seance.
	return `<h2 class="page-heading">Liste des films</h2><script>var x = '<a data-seance="1">';</script>` + strings.Join(films, "")
}

var (
	currentWeek = []string{"Aujourd'hui", "Jeudi<br>31 D&eacute;cembre 2026", "Vendredi<br>1 Janvier 2027", "Samedi<br>2 Janvier 2027", "Dimanche<br>3 Janvier 2027", "Lundi<br>4 Janvier 2027", "Mardi<br>5 Janvier 2027"}
	nextWeek    = []string{"Mercredi<br>6 Janvier 2027", "Jeudi<br>7 Janvier 2027"}
	yearEnd     = `<option value="2026-12-30">Du Mercredi 30 D&eacute;cembre 2026 au Jeudi 31 D&eacute;cembre 2026</option><option value="2027-01-01">Du Vendredi 1 Janvier 2027 au Mardi 5 Janvier 2027</option>`
	january     = `<option value="2027-01-06">Du Mercredi 6 Janvier 2027 au Mardi 12 Janvier 2027</option>`
)

const site = "https://concordemitry.webticket.fr/"

func sites() fakeSites {
	return fakeSites{requested: new([]string), pages: map[string]string{
		site: programmePage(
			filmBlock("3355", "ASTERIX LE ROYAUME DE NUBIE", "Alexandre Heboyan", "", yearEnd+january, table("th", currentWeek, map[int]string{0: seance("10", "14:00", "", "0") + seance("11", "16:00", "", "1"), 2: seance("12", "00:15", "VO", "0"), 6: seance("13", "20:30", "Vost", "0")})),
			filmBlock("3384", "2027 01 COUP DE COEUR SURPRISE AFCAE 3", "UNDEFINED", "", yearEnd, table("th", currentWeek, map[int]string{1: seance("14", "20:30", "", "0"), 3: seance("15", "20:30", "Muet", "0")})),
			filmBlock("765", "ALGORITHME", "Cie Les 7 Fromentins", "THEATRE", yearEnd+january, table("th", currentWeek, map[int]string{4: seance("16", "20:30", "", "0")})),
		),
		site + " 3355 2027-01-06": table("td", nextWeek, map[int]string{1: seance("17", "18:45", "", "0")}),
	}}
}

var source = Source{Cinema: "concordemitry", Website: site, Name: "Le Concorde", Address: "4 avenue des Bosquets", PostalCode: "77290", City: "Mitry-Mory"}

func options(sources ...Source) SyncOptions {
	return SyncOptions{From: "2026-12-30", Now: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), Sources: sources}
}

func TestSyncReadsProgrammeAndLaterWeeks(t *testing.T) {
	getter := sites()
	data, summary, err := Sync(t.Context(), getter, options(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := schedule.ValidateDataset(data, true); err != nil {
		t.Fatal(err)
	}
	if summary.Cinemas != 1 || summary.Movies != 2 || summary.Showtimes != 7 || summary.Skipped != 1 {
		t.Fatalf("summary=%+v", summary)
	}
	// Only the week the programme does not show is read, and none for the play.
	if want := []string{site, site + " 3355 2027-01-06"}; !slices.Equal(*getter.requested, want) {
		t.Fatalf("requested=%v", *getter.requested)
	}
	got := map[string]string{}
	for _, s := range data.Showtimes {
		got[s.ProviderShowingID] = fmt.Sprintf("%s %s-%s %s/%s %s %s", s.ServiceDate, s.StartTime.Format("02T15:04"), s.EndTime.Format("15:04"), s.Language, s.ProviderVersion, s.Format, s.Movie.ProviderID)
		if s.BookingURL != site+"film_detail.php?id_film="+strings.TrimPrefix(s.Movie.ProviderID, "concordemitry-")+"#acheter" {
			t.Fatalf("booking=%s", s.BookingURL)
		}
	}
	for id, want := range map[string]string{
		"concordemitry-10": "2026-12-30 30T14:00-15:26 VF/VF 2D concordemitry-3355",
		"concordemitry-11": "2026-12-30 30T16:00-17:26 VF/VF 3D concordemitry-3355",
		"concordemitry-12": "2027-01-01 02T00:15-01:41 VOSTFR/VO 2D concordemitry-3355",
		"concordemitry-13": "2027-01-05 05T20:30-21:56 VOSTFR/Vost 2D concordemitry-3355",
		"concordemitry-14": "2026-12-31 31T20:30-21:56 / 2D concordemitry-3384",
		"concordemitry-15": "2027-01-02 02T20:30-21:56 / 2D concordemitry-3384",
		"concordemitry-17": "2027-01-07 07T18:45-20:11 VF/VF 2D concordemitry-3355",
	} {
		if got[id] != want {
			t.Errorf("%s\n got %s\nwant %s", id, got[id], want)
		}
	}
	movie := data.Showtimes[0].Movie
	if movie.Title != "ASTERIX LE ROYAUME DE NUBIE" || movie.RuntimeMinutes != 86 || movie.PosterURL != "https://fr.web.img5.acsta.net/img/5d/82/3355.jpg" || !slices.Equal(movie.SourceDirectors, []string{"Alexandre Heboyan"}) {
		t.Fatalf("movie=%+v", movie)
	}
}

func TestSyncRejectsUnreadablePages(t *testing.T) {
	week := site + " 3355 2027-01-06"
	film := func(tables string) string {
		return programmePage(filmBlock("1", "A", "B", "", yearEnd, tables))
	}
	for name, change := range map[string]func(map[string]string){
		"missing week":     func(p map[string]string) { delete(p, week) },
		"week without day": func(p map[string]string) { p[week] = "<html>" },
		"redesign":         func(p map[string]string) { p[site] = "<html>" },
		"orphan session":   func(p map[string]string) { p[site] += seance("99", "14:00", "", "0") },
		"film twice":       func(p map[string]string) { p[site] = p[site] + filmBlock("3355", "A", "B", "", "", "") },
		"only today":       func(p map[string]string) { p[site] = film(table("th", []string{"Aujourd'hui"}, nil)) },
		"days apart": func(p map[string]string) {
			p[site] = film(table("th", []string{"Lundi 4 Janvier 2027", "Mercredi 6 Janvier 2027"}, nil))
		},
		"session time": func(p map[string]string) {
			p[site] = film(table("th", currentWeek, map[int]string{0: seance("1", "complet", "", "0")}))
		},
		"session id": func(p map[string]string) {
			p[site] = film(table("th", currentWeek, map[int]string{0: seance("x", "14:00", "", "0")}))
		},
	} {
		getter := sites()
		change(getter.pages)
		data, _, err := Sync(t.Context(), getter, options(source))
		var failed *schedule.SourceError
		if !errors.As(err, &failed) || failed.Key != source.Cinema || len(data.Showtimes) != 0 {
			t.Errorf("%s accepted or not attributed: %v", name, err)
		}
	}
}

func TestSyncRejectsSources(t *testing.T) {
	if _, _, err := Sync(t.Context(), sites(), options()); !errors.Is(err, ErrNoSources) {
		t.Fatalf("err=%v", err)
	}
	nameless, insecure, page, sameSite := source, source, source, source
	nameless.Name, insecure.Website, page.Website, sameSite.Cinema = "", "http://concordemitry.webticket.fr/", site+"horaires.php", "autre"
	for name, list := range map[string][]Source{"nameless": {nameless}, "insecure": {insecure}, "page": {page}, "twice": {source, source}, "same site": {source, sameSite}} {
		if _, _, err := Sync(t.Context(), sites(), options(list...)); !errors.Is(err, ErrShape) {
			t.Fatalf("%s err=%v", name, err)
		}
	}
}
