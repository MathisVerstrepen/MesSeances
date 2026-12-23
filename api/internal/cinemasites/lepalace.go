package cinemasites

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/markup"
	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

// Le Palace (Martigues) lists its films on one page, and each film page has all
// the sessions on sale, by day. Sessions that have started leave the page.

const lePalaceHost = "www.cinema-lepalace.com"

var (
	lePalaceFilm    = regexp.MustCompile(`^https://www\.cinema-lepalace\.com/films/([A-Za-z0-9_-]+)$`)
	lePalaceBooking = regexp.MustCompile(`^https://www\.cinema-lepalace\.com/reservation/([1-9][0-9]{0,18})$`)
	lePalaceDay     = regexp.MustCompile(`^selected === '([0-9]{4})([0-9]{2})([0-9]{2})'$`)
	lePalaceClock   = regexp.MustCompile(`^([0-9]{1,2}):([0-9]{2})$`)
)

func readLePalace(ctx context.Context, getter Getter, _ string, location *time.Location) (programme, error) {
	var p programme
	index, err := getter.Page(ctx, "https://"+lePalaceHost+"/films")
	if err != nil {
		return p, err
	}
	slugs, err := lePalaceFilms(index)
	if err != nil {
		return p, err
	}
	type page struct {
		sessions []session
		removed  bool
	}
	pages, err := parallel.MapOrdered(ctx, slugs, parallel.Options{Workers: min(filmPageWorkers, len(slugs))}, func(ctx context.Context, slug string) (page, error) {
		body, err := getter.Page(ctx, "https://"+lePalaceHost+"/films/"+slug)
		if removed(err) {
			return page{removed: true}, nil
		}
		if err != nil {
			return page{}, err
		}
		sessions, err := parseLePalaceFilm(body, slug, location)
		if err != nil {
			return page{}, fmt.Errorf("film %s: %w", slug, err)
		}
		return page{sessions: sessions}, nil
	})
	if err != nil {
		return p, err
	}
	for _, page := range pages {
		if page.removed {
			p.filmPageFailures++
		}
		p.sessions = append(p.sessions, page.sessions...)
	}
	return p, nil
}

func lePalaceFilms(body []byte) ([]string, error) {
	root, err := markup.Parse(body)
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, link := range markup.All(root, markup.Tagged("a")) {
		if m := lePalaceFilm.FindStringSubmatch(markup.Attr(link, "href")); m != nil && !slices.Contains(slugs, m[1]) {
			slugs = append(slugs, m[1])
		}
	}
	if len(slugs) == 0 || len(slugs) > maxFilmPages {
		return nil, fmt.Errorf("%w: %d films", ErrShape, len(slugs))
	}
	return slugs, nil
}

func parseLePalaceFilm(body []byte, slug string, location *time.Location) ([]session, error) {
	root, err := markup.Parse(body)
	if err != nil {
		return nil, err
	}
	f := film{slug: slug}
	if title := markup.First(root, func(n *html.Node) bool { return n.Data == "meta" && markup.Attr(n, "property") == "og:title" }); title != nil {
		f.title, _ = strings.CutSuffix(markup.Clean(markup.Attr(title, "content")), " - Cinéma le Palace Martigues")
	}
	if f.title == "" {
		return nil, fmt.Errorf("%w: title", ErrShape)
	}
	if icon := markup.First(root, markup.Classed("icon-access_time")); icon != nil {
		f.runtime = markup.Minutes(markup.Text(icon.Parent))
	}
	for _, line := range markup.All(root, markup.Tagged("div")) {
		if names, ok := strings.CutPrefix(markup.Text(line), "Réalisé par "); ok {
			f.directors = schedule.SplitDirectors(names)
			break
		}
	}
	// The page shows the start of the synopsis, and all of it in a popup.
	popup := markup.First(root, func(n *html.Node) bool { return markup.Attr(n, "x-show") == "show" })
	if synopsis := markup.Text(markup.First(popup, markup.Classed("text-white"))); len(synopsis) <= maxOverview {
		f.overview = synopsis
	}

	var sessions []session
	for _, day := range markup.All(root, func(n *html.Node) bool { return lePalaceDay.MatchString(markup.Attr(n, "x-show")) }) {
		date := strings.Join(lePalaceDay.FindStringSubmatch(markup.Attr(day, "x-show"))[1:], "-")
		for _, link := range markup.All(day, lePalaceSession) {
			x, err := parseLePalaceSession(link, date, location)
			if err != nil {
				return nil, err
			}
			x.film = f
			sessions = append(sessions, x)
		}
	}
	if len(sessions) != len(markup.All(root, lePalaceSession)) {
		return nil, fmt.Errorf("%w: sessions outside a day", ErrShape)
	}
	return sessions, nil
}

func lePalaceSession(n *html.Node) bool {
	return n.Data == "a" && strings.Contains(markup.Attr(n, "href"), "/reservation/")
}

func parseLePalaceSession(link *html.Node, date string, location *time.Location) (session, error) {
	id := lePalaceBooking.FindStringSubmatch(markup.Attr(link, "href"))
	lines := markup.All(link, markup.Tagged("div"))
	if id == nil || len(lines) != 2 {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	clock := lePalaceClock.FindStringSubmatch(markup.Text(lines[0]))
	if clock == nil {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	start, ok := schedule.SessionStart(date, clock[1], clock[2], location)
	if !ok {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	x := session{id: id[1], date: date, start: start, format: schedule.Format2D}
	// « VF, 3D, INFINITYVISION, ATMOS, 4K »
	for _, part := range strings.Split(markup.Text(lines[1]), ",") {
		part = strings.TrimSpace(part)
		if language, ok := language(part); ok {
			x.language, x.version = language, part
		}
		switch part {
		case "INFINITYVISION":
			x.format = schedule.FormatInfinityVision
		case "3D":
			if x.format == schedule.Format2D {
				x.format = schedule.Format3D
			}
		}
	}
	return x, nil
}
