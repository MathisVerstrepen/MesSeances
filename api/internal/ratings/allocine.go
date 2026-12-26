package ratings

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// AlloCiné film pages give the press and the public ratings with their counts.
// Everything is read from the visible page: its structured data never holds the
// press rating and is missing on some films.

const allocineOrigin = "https://www.allocine.fr/film/fichefilm_gen_cfilm="

var allocineURL = regexp.MustCompile(`^https://www\.allocine\.fr/film/fichefilm_gen_cfilm=[1-9][0-9]{0,11}\.html$`)

func allocine(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, allocineURL, false)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "allocine", Every: pageRunPeriod, Refresh: pageRefresh,
		// These connectors use the AlloCiné ID as their film ID. It covers
		// recent French films, where Wikidata is weakest.
		Links: []Links{
			deps.matchedSources(`^[1-9][0-9]{0,11}$`, "cgr", "webedia", "noecinemas", "veo", "grandecran", "cinemovida"),
			deps.wikidata("P1265", `^[1-9][0-9]{0,11}$`),
		},
		Extract: extractPages(func(ctx context.Context, id string) ([]byte, error) {
			return fetch.page(ctx, allocineOrigin+id+".html")
		}, parseAllocine),
	}, nil
}

var (
	allocineRuntime = regexp.MustCompile(`(\d{1,2})h\s*(\d{1,2})min`)
	allocineYear    = regexp.MustCompile(`\b(\d{4})\b`)
	allocineCount   = regexp.MustCompile(`^(\d[\d\s.]*) (critiques?|notes?)`)
	allocineKinds   = map[string]Kind{"presse": Press, "spectateurs": Audience}
)

func parseAllocine(body []byte) (filmPage, error) {
	root, err := parseHTML(body)
	if err != nil {
		return filmPage{}, err
	}
	page := filmPage{}
	for node := range root.Descendants() {
		if node.Type == html.ElementNode && node.Data == "meta" && attribute(node, "property") == "og:title" {
			page.Titles = append(page.Titles, attribute(node, "content"))
		}
	}
	info := withClass(root, "meta-body-info")
	if len(page.Titles) == 0 || len(info) == 0 {
		return filmPage{}, errFormat
	}
	for _, original := range withClass(root, "meta-body-original-title") {
		for _, value := range withClass(original, "dark-grey") {
			page.Titles = append(page.Titles, textOf(value))
		}
	}
	text := textOf(info[0])
	if match := allocineRuntime.FindStringSubmatch(text); match != nil {
		hours, _ := strconv.Atoi(match[1])
		minutes, _ := strconv.Atoi(match[2])
		page.Runtime = hours*60 + minutes
	}
	if match := allocineYear.FindStringSubmatch(text); match != nil {
		year, _ := strconv.Atoi(match[1])
		page.Years = append(page.Years, year)
	}
	if credits := withClass(root, "meta-body-direction"); len(credits) > 0 {
		for _, name := range strings.Split(strings.TrimPrefix(textOf(credits[0]), "De "), ",") {
			page.Directors = append(page.Directors, strings.TrimSpace(name))
		}
	}
	// The cards of other films, further down, have ratings of their own.
	holders := withClass(root, "rating-holder")
	if len(holders) == 0 {
		return page, nil
	}
	for _, item := range withClass(holders[0], "rating-item") {
		titles, scores, counts := withClass(item, "rating-title"), withClass(item, "stareval-note"), withClass(item, "stareval-review")
		if len(titles) == 0 {
			return filmPage{}, errFormat
		}
		kind, wanted := allocineKinds[strings.ToLower(textOf(titles[0]))]
		if !wanted {
			continue // « Mes amis ».
		}
		if len(scores) == 0 || len(counts) == 0 {
			return filmPage{}, errFormat
		}
		score, scoreErr := strconv.ParseFloat(strings.Replace(textOf(scores[0]), ",", ".", 1), 64)
		count := allocineCount.FindStringSubmatch(textOf(counts[0]))
		if scoreErr != nil || count == nil {
			return filmPage{}, errFormat
		}
		total, _ := strconv.Atoi(strings.NewReplacer(" ", "", ".", "").Replace(count[1]))
		page.Ratings = append(page.Ratings, Rating{Kind: kind, Score: score, Scale: 5, Count: total})
	}
	return page, nil
}

const (
	pageGap       = 2 * time.Second
	pageRunPeriod = 6 * time.Hour
)
