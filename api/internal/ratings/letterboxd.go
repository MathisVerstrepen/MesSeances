package ratings

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"

	"golang.org/x/net/html"
)

// Letterboxd film pages give the members' weighted average in the data they
// publish for search engines, and name their TMDB film, which settles the match.
// Under about 200 votes there is no average: the film counts as unrated.
//
// The votes of each half star were on the page made to be embedded in other
// sites, which refuses us since 2026-12-29. Those already read are kept.

const letterboxdOrigin = "https://letterboxd.com/film/"

var letterboxdURL = regexp.MustCompile(`^https://letterboxd\.com/film/([a-z0-9-]{1,200})/$`)

func letterboxd(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, letterboxdURL)
	if err != nil {
		return Source{}, err
	}
	fetch.redirect = true // Renamed films redirect to their new page.
	return Source{
		Key: "letterboxd", Every: pageRunPeriod, Refresh: pageRefresh,
		// No open page is found by TMDB ID.
		Links: []Links{deps.checkedPages("letterboxd"), deps.wikidata("P6127", `^[a-z0-9-]{1,200}$`)},
		Extract: extractPages(func(ctx context.Context, slug string) ([]byte, error) {
			return fetch.page(ctx, letterboxdOrigin+slug+"/")
		}, parseLetterboxd, nil),
	}, nil
}

func parseLetterboxd(body []byte) (filmPage, error) {
	root, err := parseHTML(body)
	if err != nil {
		return filmPage{}, err
	}
	var tmdbID int64
	var slug string
	for node := range root.Descendants() {
		switch {
		case node.Type != html.ElementNode:
		case node.Data == "body" && attribute(node, "data-tmdb-type") == "movie":
			tmdbID, _ = strconv.ParseInt(attribute(node, "data-tmdb-id"), 10, 64)
		case node.Data == "meta" && attribute(node, "property") == "og:url":
			if match := letterboxdURL.FindStringSubmatch(attribute(node, "content")); match != nil {
				slug = match[1]
			}
		}
	}
	for _, block := range structuredData(root) {
		var film movieLD
		if json.Unmarshal(block, &film) == nil && film.Type == "Movie" {
			page := film.page()
			page.TMDBID, page.SiteID = tmdbID, slug
			return page, nil
		}
	}
	return filmPage{}, errFormat
}
