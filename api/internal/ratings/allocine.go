package ratings

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// AlloCiné film pages give the press and the public ratings with their counts,
// and the score of each press title. A second page splits the written reviews of
// the public between the stars, not all its ratings: no open page does.
// Everything is read from the visible page: its structured data never holds the
// press rating and is missing on some films.

const (
	allocineOrigin        = "https://www.allocine.fr/film/fichefilm_gen_cfilm="
	allocineReviewsOrigin = "https://www.allocine.fr/film/fichefilm-"
	allocineReviewsPath   = "/critiques/spectateurs/"
	allocineScale         = 5
)

var allocineURL = regexp.MustCompile(`^https://www\.allocine\.fr/film/fichefilm(_gen_cfilm=[1-9][0-9]{0,11}\.html|-[1-9][0-9]{0,11}/critiques/spectateurs/)$`)

func allocine(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, allocineURL)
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
		}, parseAllocine, func(ctx context.Context, id string) ([]int, error) {
			body, err := fetch.page(ctx, allocineReviewsOrigin+id+allocineReviewsPath)
			if err != nil {
				return nil, err
			}
			return parseAllocineVotes(body)
		}),
	}, nil
}

var (
	allocineRuntime = regexp.MustCompile(`(\d{1,2})h\s*(\d{1,2})min`)
	allocineYear    = regexp.MustCompile(`\b(\d{4})\b`)
	allocineCount   = regexp.MustCompile(`^(\d[\d\s.]*) (critiques?|notes?)`)
	allocineWritten = regexp.MustCompile(`(\d[\d\s.]*) critiques?$`)
	allocineStars   = regexp.MustCompile(`\bn(\d{2})\b`)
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
		rating := Rating{Kind: kind, Score: score, Scale: allocineScale, Count: allocineNumber(count[1])}
		if kind == Press {
			rating.Reviews = allocineReviews(root)
		} else if written := allocineWritten.FindStringSubmatch(textOf(counts[0])); written != nil {
			page.Split = allocineNumber(written[1])
		}
		page.Ratings = append(page.Ratings, rating)
	}
	return page, nil
}

func allocineNumber(value string) int {
	number, _ := strconv.Atoi(strings.NewReplacer(" ", "", ".", "").Replace(value))
	return number
}

// parseAllocineVotes reads the number of written reviews of each star. Half
// stars count with the star below: 0 is half a star, 4 is 4 or 4.5.
func parseAllocineVotes(body []byte) ([]int, error) {
	root, err := parseHTML(body)
	if err != nil {
		return nil, err
	}
	// Each review further down has stars of its own.
	blocks := withClass(root, "reviews-users-by-note")
	if len(blocks) != 1 {
		return nil, errFormat
	}
	return splitVotes(withClass(blocks[0], "item"), allocineScale, 0, "number-star-num", func(row *html.Node) (int, bool) {
		counts := withClass(row, "nb")
		if len(counts) != 1 {
			return 0, false
		}
		match := allocineCount.FindStringSubmatch(textOf(counts[0]))
		if match == nil {
			return 0, false
		}
		return allocineNumber(match[1]), true
	})
}

// allocineReviews reads the titles listed further down the page, each beside
// stars whose class gives ten times the score: "n35" is 3.5.
func allocineReviews(root *html.Node) []Review {
	var reviews []Review
	for _, list := range withClass(root, "reviews-press-list") {
		for _, item := range withClass(list, "stareval") {
			names, stars := withClass(item, "stareval-link-info"), withClass(item, "rating-mdl")
			if len(names) == 0 || len(stars) == 0 {
				return nil
			}
			match := allocineStars.FindStringSubmatch(attribute(stars[0], "class"))
			outlet := textOf(names[0])
			if match == nil || outlet == "" {
				return nil
			}
			tenths, _ := strconv.Atoi(match[1])
			if tenths > 10*allocineScale {
				return nil
			}
			reviews = append(reviews, Review{Outlet: outlet, Score: float64(tenths) / 10})
		}
	}
	return reviews
}

const (
	pageGap       = 2 * time.Second
	pageRunPeriod = 6 * time.Hour
)
