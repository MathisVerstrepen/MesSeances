package ratings

import (
	"context"
	"encoding/json"
	"regexp"
)

// UGC film pages give the « note certifiée UGC », left by loyalty members about
// a screening they attended. Films keep it after leaving the programme.

const ugcOrigin = "https://www.ugc.fr/film.html?id="

var ugcURL = regexp.MustCompile(`^https://www\.ugc\.fr/film\.html\?id=[1-9][0-9]{0,11}$`)

func ugc(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, ugcURL, false)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "ugc", Every: pageRunPeriod, Refresh: pageRefresh,
		Links: []Links{deps.matchedSources(`^[1-9][0-9]{0,11}$`, "ugc")},
		Extract: extractPages(func(ctx context.Context, id string) ([]byte, error) {
			return fetch.page(ctx, ugcOrigin+id)
		}, parseUGC),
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
			return page.Film.page(), nil
		}
	}
	return filmPage{}, errFormat
}
