package ratings

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"

	"golang.org/x/net/html"
)

// UGC film pages give the « note certifiée UGC », left by loyalty members about
// a screening they attended. Films keep it after leaving the programme. The
// window opened by a click on it splits the votes, without naming the film: it
// is only read for a page already checked.

const (
	ugcOrigin = "https://www.ugc.fr/film.html?id="
	ugcWindow = "https://www.ugc.fr/filmRatingAction!displayModal.action?filmId="
	ugcScale  = 5
)

var (
	ugcURL   = regexp.MustCompile(`^https://www\.ugc\.fr/(film\.html\?id|filmRatingAction!displayModal\.action\?filmId)=[1-9][0-9]{0,11}$`)
	ugcShare = regexp.MustCompile(`^width:\s*(\d{1,3})%;?$`)
)

func ugc(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, ugcURL)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "ugc", Every: pageRunPeriod, Refresh: pageRefresh,
		Links: []Links{deps.matchedSources(`^[1-9][0-9]{0,11}$`, "ugc")},
		Extract: extractPages(func(ctx context.Context, id string) ([]byte, error) {
			return fetch.page(ctx, ugcOrigin+id)
		}, parseUGC, func(ctx context.Context, id string) ([]int, error) {
			body, err := fetch.page(ctx, ugcWindow+id)
			if err != nil {
				return nil, err
			}
			return parseUGCVotes(body)
		}),
	}, nil
}

func parseUGC(body []byte) (filmPage, error) {
	root, err := parseHTML(body)
	if err != nil {
		return filmPage{}, err
	}
	for _, block := range structuredData(root) {
		var page struct {
			Film movieLD `json:"mainEntity"`
		}
		if json.Unmarshal(block, &page) == nil && page.Film.Type == "Movie" && page.Film.Name != "" {
			film := page.Film.page()
			film.Split = film.votes()
			return film, nil
		}
	}
	return filmPage{}, errFormat
}

// parseUGCVotes reads the percentage of the votes each star got. Rounded one by
// one, they add up to about 100.
func parseUGCVotes(body []byte) ([]int, error) {
	root, err := parseHTML(body)
	if err != nil {
		return nil, err
	}
	details := withClass(root, "notation-detail")
	if len(details) != 1 {
		return nil, errFormat
	}
	total := 0
	votes, err := splitVotes(withClass(details[0], "rating-wrapper"), ugcScale, 1, "rating", func(row *html.Node) (int, bool) {
		bars := withClass(row, "bar-filled")
		if len(bars) != 1 {
			return 0, false
		}
		match := ugcShare.FindStringSubmatch(attribute(bars[0], "style"))
		if match == nil {
			return 0, false
		}
		share, _ := strconv.Atoi(match[1])
		total += share
		return share, true
	})
	if err != nil || total < 97 || total > 103 {
		return nil, errFormat
	}
	return votes, nil
}
