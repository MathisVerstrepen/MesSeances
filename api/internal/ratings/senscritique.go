package ratings

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// SensCritique answers about many films per request through the GraphQL endpoint
// its own pages use. A film has a rating from about twenty votes.

const (
	sensCritiqueEndpoint = "https://apollo.senscritique.com/"
	sensCritiqueBatch    = 100
	sensCritiqueScale    = 10
	sensCritiqueFilm     = 1 // The "universe" of films, among books, games...
)

var sensCritiqueURL = regexp.MustCompile(`^https://apollo\.senscritique\.com/$`)

func sensCritique(deps Dependencies) (Source, error) {
	fetch, err := newFetcher(deps.Proxies, deps.Timeout, pageGap, sensCritiqueURL, false)
	if err != nil {
		return Source{}, err
	}
	return Source{
		Key: "senscritique", Every: day,
		// Resolved each week by package senscritique.
		Links: []Links{deps.metadataColumn("senscritique_id")},
		Extract: func(ctx context.Context, films []Film, emit func(Result) error) error {
			return extractSensCritique(ctx, films, func(ctx context.Context, body []byte) ([]byte, error) {
				return fetch.postJSON(ctx, sensCritiqueEndpoint, body)
			}, emit)
		},
	}, nil
}

type sensCritiqueProduct struct {
	ID             int64    `json:"id"`
	Universe       int      `json:"universe"`
	Title          string   `json:"title"`
	OriginalTitle  string   `json:"originalTitle"`
	Year           int      `json:"yearOfProduction"`
	Release        string   `json:"dateReleaseOriginal"`
	FrenchRelease  string   `json:"frenchReleaseDate"`
	DurationSecond int      `json:"duration"`
	Rating         *float64 `json:"rating"`
	Stats          struct {
		Count int `json:"ratingCount"`
	} `json:"stats"`
	Details struct {
		Split map[string]int `json:"split"`
	} `json:"statsDetails"`
	Directors []personLD `json:"directors"`
}

// votes lists the votes for each score, or nothing when some are missing.
func (p *sensCritiqueProduct) votes() []int {
	votes, total := []int{}, 0
	for score := range sensCritiqueScale {
		count, given := p.Details.Split["rating"+strconv.Itoa(score+1)]
		if !given || count < 0 {
			return nil
		}
		votes, total = append(votes, count), total+count
	}
	if total == 0 {
		return nil
	}
	return votes
}

var sensCritiqueSplit = func() string {
	var fields strings.Builder
	for score := range sensCritiqueScale {
		fields.WriteString("rating" + strconv.Itoa(score+1) + " ")
	}
	return "statsDetails{split{" + strings.TrimSpace(fields.String()) + "}}"
}()

func extractSensCritique(ctx context.Context, films []Film, post func(context.Context, []byte) ([]byte, error), emit func(Result) error) error {
	for start := 0; start < len(films); start += sensCritiqueBatch {
		batch := films[start:min(start+sensCritiqueBatch, len(films))]
		body, err := post(ctx, sensCritiqueQuery(batch))
		if err != nil {
			return err
		}
		var answer struct {
			Data   map[string]*sensCritiqueProduct `json:"data"`
			Errors []json.RawMessage               `json:"errors"`
		}
		if json.Unmarshal(body, &answer) != nil || len(answer.Errors) > 0 || answer.Data == nil {
			return errFormat
		}
		for _, film := range batch {
			product, answered := answer.Data["p"+film.SiteIDs[0]]
			if !answered || product != nil && strconv.FormatInt(product.ID, 10) != film.SiteIDs[0] {
				return errFormat
			}
			if err := emit(product.result(film)); err != nil {
				return err
			}
		}
	}
	return nil
}

func sensCritiqueQuery(films []Film) []byte {
	var query strings.Builder
	query.WriteString("query FilmRatings{")
	for _, film := range films {
		id := film.SiteIDs[0] // Digits only: read from an integer column.
		query.WriteString("p" + id + ":product(id:" + id + "){id universe title originalTitle yearOfProduction dateReleaseOriginal frenchReleaseDate duration rating stats{ratingCount} " + sensCritiqueSplit + " directors{name}} ")
	}
	query.WriteString("}")
	body, _ := json.Marshal(map[string]string{"operationName": "FilmRatings", "query": query.String()})
	return body
}

func (p *sensCritiqueProduct) result(film Film) Result {
	result := Result{TMDBID: film.TMDBID, SiteID: film.SiteIDs[0]}
	if p == nil {
		result.Status = NotFound
		return result
	}
	page := identity{Titles: []string{p.Title, p.OriginalTitle}, Runtime: p.DurationSecond / 60}
	for _, year := range []int{p.Year, leadingYear(p.Release), leadingYear(p.FrenchRelease)} {
		if year > 0 {
			page.Years = append(page.Years, year)
		}
	}
	for _, director := range p.Directors {
		page.Directors = append(page.Directors, director.Name)
	}
	switch {
	case p.Universe != sensCritiqueFilm || !film.matches(page):
		result.Status = Mismatch
	case p.Rating == nil:
		result.Status = Unrated
	default:
		result.Status, result.Ratings = Rated, []Rating{{Kind: Audience, Score: *p.Rating, Scale: sensCritiqueScale, Count: p.Stats.Count, Votes: p.votes()}}
	}
	return result
}
