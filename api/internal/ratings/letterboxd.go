package ratings

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"

	"golang.org/x/net/html"
)

// Letterboxd film pages give the members' weighted average, and name their TMDB
// film. The redirects from a TMDB ID answer with a browser challenge, so the
// pages are found through Wikidata only.

const letterboxdOrigin = "https://letterboxd.com/film/"

var letterboxdURL = regexp.MustCompile(`^https://letterboxd\.com/film/[a-z0-9-]{1,200}/$`)

func letterboxd(deps Dependencies) (Source, error) {
	// Renamed films redirect to their new page.
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, letterboxdURL, true)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "letterboxd", Every: pageRunPeriod, Refresh: pageRefresh,
		Links: []Links{deps.wikidata("P6127", `^[a-z0-9-]{1,200}$`)},
		Extract: extractPages(func(ctx context.Context, slug string) ([]byte, error) {
			return fetch.page(ctx, letterboxdOrigin+slug+"/")
		}, parseLetterboxd),
	}, nil
}

func parseLetterboxd(body []byte) (filmPage, error) {
	root, err := parseHTML(body)
	if err != nil {
		return filmPage{}, err
	}
	var tmdbID int64
	for node := range root.Descendants() {
		if node.Type == html.ElementNode && node.Data == "body" && attribute(node, "data-tmdb-type") == "movie" {
			tmdbID, _ = strconv.ParseInt(attribute(node, "data-tmdb-id"), 10, 64)
		}
	}
	for _, block := range structuredData(root) {
		var film movieLD
		if json.Unmarshal(block, &film) == nil && film.Type == "Movie" {
			page := film.page()
			page.TMDBID = tmdbID
			return page, nil
		}
	}
	return filmPage{}, errFormat
}
