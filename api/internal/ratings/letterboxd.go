package ratings

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Letterboxd publishes a small page for each film, made to be embedded in other
// sites: its members' weighted average and the votes of each half star. It is
// found by TMDB ID, which settles the match. Under about 200 votes it gives the
// votes without an average: the film counts as unrated.

const (
	letterboxdOrigin = "https://embed.letterboxd.com/tmdb/"
	letterboxdPath   = "/embed-histogram/"
	letterboxdScale  = 5
)

var (
	letterboxdURL     = regexp.MustCompile(`^https://embed\.letterboxd\.com/tmdb/[1-9][0-9]{0,11}/embed-histogram/$`)
	letterboxdFilm    = regexp.MustCompile(`^https://letterboxd\.com/film/([a-z0-9-]{1,200})/$`)
	letterboxdVotes   = regexp.MustCompile(`^(No|\d[\d,]*) (half-★|★+½?) ratings?\b`)
	letterboxdAverage = regexp.MustCompile(`^Weighted average of (\d(?:\.\d+)?) based on (\d[\d,]*) ratings?$`)
)

func letterboxd(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, letterboxdURL)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "letterboxd", Every: pageRunPeriod, Refresh: pageRefresh,
		Links: []Links{func(_ context.Context, tmdbIDs []int64) (map[int64][]string, error) {
			links := make(map[int64][]string, len(tmdbIDs))
			for _, id := range tmdbIDs {
				links[id] = []string{strconv.FormatInt(id, 10)}
			}
			return links, nil
		}},
		Extract: extractPages(func(ctx context.Context, id string) ([]byte, error) {
			return fetch.page(ctx, letterboxdOrigin+id+letterboxdPath)
		}, parseLetterboxd, nil),
	}, nil
}

func parseLetterboxd(body []byte) (filmPage, error) {
	root, err := parseHTML(body)
	if err != nil {
		return filmPage{}, err
	}
	blocks := withClass(root, "ratings")
	if len(blocks) != 1 {
		return filmPage{}, errFormat
	}
	film := letterboxdFilm.FindStringSubmatch(attribute(blocks[0], "href"))
	if film == nil {
		return filmPage{}, errFormat
	}
	page := filmPage{Settled: true, SiteID: film[1]}
	if len(withClass(blocks[0], "rating-histogram")) == 0 {
		return page, nil // No vote yet.
	}
	votes, err := letterboxdHalfStars(withClass(blocks[0], "barcolumn"))
	if err != nil {
		return filmPage{}, err
	}
	averages := withClass(blocks[0], "averagerating")
	if len(averages) == 0 {
		return page, nil
	}
	average := letterboxdAverage.FindStringSubmatch(attribute(averages[0], "title"))
	if average == nil {
		return filmPage{}, errFormat
	}
	score, _ := strconv.ParseFloat(average[1], 64)
	count, total := letterboxdNumber(average[2]), 0
	for _, half := range votes {
		total += half
	}
	if total != count {
		return filmPage{}, errFormat
	}
	page.Ratings = []Rating{{Kind: Audience, Score: score, Scale: letterboxdScale, Count: count, Votes: votes}}
	return page, nil
}

// letterboxdHalfStars reads the bars, from half a star to five stars. The exact
// numbers are in their titles: "59,967 half-★ ratings (3%)", "No ★★½ ratings".
func letterboxdHalfStars(bars []*html.Node) ([]int, error) {
	if len(bars) != 2*letterboxdScale {
		return nil, errFormat
	}
	votes := make([]int, len(bars))
	for i, bar := range bars {
		match := letterboxdVotes.FindStringSubmatch(attribute(bar, "title"))
		stars := strings.Repeat("★", (i+1)/2)
		if i == 0 {
			stars = "half-★"
		} else if i%2 == 0 {
			stars += "½"
		}
		if match == nil || match[2] != stars {
			return nil, errFormat
		}
		votes[i] = letterboxdNumber(match[1])
	}
	return votes, nil
}

// letterboxdNumber reads "2,302,912", and "No" as zero.
func letterboxdNumber(value string) int {
	number, _ := strconv.Atoi(strings.ReplaceAll(value, ",", ""))
	return number
}
