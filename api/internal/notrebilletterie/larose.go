package notrebilletterie

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

// The ticketing site of Le Méliès (La rose des vents, Villeneuve-d'Ascq) only
// gives film titles, in capitals without accents. Its own site has a page per
// film with the title, director, version and runtime, which links to the film's
// ticketing page. These pages complete the catalog and never decide which
// sessions exist.

// FilmPagesLaRose reads film details on larose.fr.
const FilmPagesLaRose = "larose"

const (
	laRoseHost  = "larose.fr"
	laRoseIndex = "/cinema-le-melies"
	// maxFilmPages bounds the pages read; about 40 films are announced at once.
	maxFilmPages    = 120
	filmPageWorkers = 3
)

var (
	laRoseSlug    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	laRoseRuntime = regexp.MustCompile(`^(?:([0-9]{1,2}) ?h ?([0-9]{2})?|([0-9]{1,3}) ?min)$`)
	laRoseClock   = regexp.MustCompile(`^([0-9]{1,2}):([0-9]{2})$`)
	laRoseMonths  = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

// filmDetails is what larose.fr adds to a show of the catalog.
type filmDetails struct {
	title, overview, version string
	language                 schedule.Language
	directors                []string
	runtime                  int
	// headline is the cycle a film is shown in; events are the encounters of
	// its sessions, by start.
	headline string
	events   map[int64]string
}

// labels tells what is special about the session starting at start.
func (d filmDetails) labels(start time.Time) []schedule.SessionLabel {
	return append(schedule.SessionLabelsFromText(d.events[start.Unix()], d.headline), schedule.SelectionsFromText(d.headline)...)
}

// laRoseDetails reads the film pages by show id. A page that cannot be read is
// counted: its film then keeps what the ticketing site says.
func laRoseDetails(ctx context.Context, getter Getter, location *time.Location) (map[string]filmDetails, int, error) {
	index, err := getter.FilmPage(ctx, laRoseIndex)
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	paths := laRosePaths(index)
	if err != nil || len(paths) == 0 {
		return nil, 1, nil
	}
	type page struct {
		show    string
		details filmDetails
		failed  bool
	}
	pages, err := parallel.MapOrdered(ctx, paths, parallel.Options{Workers: min(filmPageWorkers, len(paths))}, func(ctx context.Context, path string) (page, error) {
		body, err := getter.FilmPage(ctx, path)
		if ctx.Err() != nil {
			return page{}, ctx.Err()
		}
		if err != nil {
			return page{failed: true}, nil
		}
		show, details, err := parseLaRoseFilm(body, location)
		return page{show: show, details: details, failed: err != nil}, nil
	})
	if err != nil {
		return nil, 0, err
	}
	details, failures := map[string]filmDetails{}, 0
	for _, p := range pages {
		switch {
		case p.failed:
			failures++
		case p.show != "":
			details[p.show] = p.details
		}
	}
	return details, failures, nil
}

// laRosePaths lists the pages of the films with announced sessions.
func laRosePaths(body []byte) []string {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	var paths []string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path, query, _ := strings.Cut(attr(n, "href"), "?")
		slug, ok := strings.CutPrefix(path, laRoseIndex+"/")
		if ok && strings.HasPrefix(query, "show_session=") && laRoseSlug.MatchString(slug) && !slices.Contains(paths, path) && len(paths) < maxFilmPages {
			paths = append(paths, path)
		}
	}
	return paths
}

// parseLaRoseFilm reads a film page. The show id is empty for a film that is
// not on sale yet.
func parseLaRoseFilm(body []byte, location *time.Location) (string, filmDetails, error) {
	details := filmDetails{events: map[int64]string{}}
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", details, fmt.Errorf("%w: film page", ErrShape)
	}
	show := ""
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h1" && details.title == "":
			details.title = clean(text(n))
			if before := sibling(n, false); before != nil {
				details.headline = clean(text(before))
			}
			if after := sibling(n, true); after != nil {
				if names, ok := strings.CutPrefix(clean(text(after)), "de "); ok {
					details.directors = schedule.SplitDirectors(names)
				}
			}
		case n.Data == "a" && show == "":
			show = laRoseShow(attr(n, "href"))
		case hasClass(n, "field--name-field-texte") && details.overview == "":
			if p := first(n, func(c *html.Node) bool { return c.Data == "p" }); p != nil {
				details.overview = clean(text(p))
			}
		case hasClass(n, "lb_session-accordion-item"):
			details.addEvent(n, location)
		case n.Data == "div" && n.FirstChild != nil && n.FirstChild == n.LastChild && n.FirstChild.Type == html.TextNode:
			details.addAttributes(clean(n.FirstChild.Data))
		}
	}
	if details.title == "" {
		return "", details, fmt.Errorf("%w: film page", ErrShape)
	}
	return show, details, nil
}

// laRoseShow is the show id of a link to the ticketing site.
func laRoseShow(href string) string {
	u, err := url.Parse(href)
	if err != nil || u.Host != "larose.notre-billetterie.fr" {
		return ""
	}
	return u.Query().Get("spec")
}

// addAttributes reads the line « Corée du Sud / VOSTFR (Coréen) / 2h04 / Drame /
// Avec … », whose parts come in any order. Other lines hold no version.
func (d *filmDetails) addAttributes(line string) {
	parts := strings.Split(line, " / ")
	if len(parts) < 3 || d.version != "" || d.runtime != 0 {
		return
	}
	for _, part := range parts {
		if m := laRoseRuntime.FindStringSubmatch(part); m != nil {
			hours, _ := strconv.Atoi(m[1])
			minutes, _ := strconv.Atoi(m[2] + m[3])
			d.runtime = hours*60 + minutes
			continue
		}
		version, _, _ := strings.Cut(part, " (")
		if language, ok := laRoseLanguage(version); ok {
			d.language, d.version = language, version
		}
	}
}

func laRoseLanguage(version string) (schedule.Language, bool) {
	switch strings.ToLower(version) {
	case "version française", "vf":
		return schedule.LanguageVF, true
	// « VOSFTR » is a recurring typing error of the site.
	case "vostfr", "vosftr", "vostf", "vost":
		return schedule.LanguageVOSTFR, true
	case "vfstfr", "vfstf", "version française sous-titrée":
		return schedule.LanguageVFSTF, true
	case "vo", "version originale":
		return schedule.LanguageVO, true
	default:
		return "", false
	}
}

// addEvent keeps the encounter announced for a session, if any.
func (d *filmDetails) addEvent(item *html.Node, location *time.Location) {
	badge := first(item, func(c *html.Node) bool { return attr(c, "data-term-name") != "" })
	date := first(item, func(c *html.Node) bool { return attr(c, "data-month") != "" })
	clock := first(item, func(c *html.Node) bool { return hasClass(c, "lb_session-hour") })
	if badge == nil || date == nil || clock == nil {
		return
	}
	day, errDay := strconv.Atoi(attr(date, "data-day"))
	year, errYear := strconv.Atoi(attr(date, "data-year"))
	month := slices.Index(laRoseMonths, strings.ToLower(attr(date, "data-month"))) + 1
	m := laRoseClock.FindStringSubmatch(clean(text(clock)))
	if errDay != nil || errYear != nil || month == 0 || m == nil {
		return
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	d.events[time.Date(year, time.Month(month), day, hour, minute, 0, 0, location).Unix()] = clean(text(badge))
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

func text(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

// first is the first element below n that matches.
func first(n *html.Node, match func(*html.Node) bool) *html.Node {
	for c := range n.Descendants() {
		if c.Type == html.ElementNode && match(c) {
			return c
		}
	}
	return nil
}

// sibling is the element next to n, after or before it.
func sibling(n *html.Node, after bool) *html.Node {
	for {
		if after {
			n = n.NextSibling
		} else {
			n = n.PrevSibling
		}
		if n == nil || n.Type == html.ElementNode {
			return n
		}
	}
}
