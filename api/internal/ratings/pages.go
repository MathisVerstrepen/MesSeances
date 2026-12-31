package ratings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const (
	maxPagesPerFilm = 3
	// maxFailures ends a run when this many films in a row have no usable
	// answer: the site is down or its pages have changed.
	maxFailures = 5
	// minVotes is the number of votes under which their split says little.
	minVotes = 20
)

var errRepeatedFailures = errors.New("too many consecutive failures")

// filmPage is what a parser reads on the page of one film.
type filmPage struct {
	identity
	TMDBID  int64  // Known on some sites only; it then settles the match.
	SiteID  string // The film's identifier on the site, when the page tells it.
	Ratings []Rating
	Split   int // Votes that a second page splits between the scores.
}

func (p filmPage) about(film Film) bool {
	if p.TMDBID != 0 {
		return p.TMDBID == film.TMDBID
	}
	return film.matches(p.identity)
}

func (p filmPage) votes() (total int) {
	for _, rating := range p.Ratings {
		total += rating.Count
	}
	return total
}

// extractPages reads sites that have one page per film. On some, votes reads a
// second page: how the votes of the public rating split. Trouble there ends its
// use for the run and is reported last, once every score is read.
func extractPages(fetch func(ctx context.Context, siteID string) ([]byte, error), parse func([]byte) (filmPage, error), votes func(ctx context.Context, siteID string) ([]int, error)) func(context.Context, []Film, func(Result) error) error {
	return func(ctx context.Context, films []Film, emit func(Result) error) error {
		failures, votesFailures := 0, 0
		var votesErr error
		for _, film := range films {
			result, split, err := readPages(ctx, film, fetch, parse)
			if err != nil {
				return err
			}
			if votes != nil && votesErr == nil && split >= minVotes {
				read, err := votes(ctx, result.SiteID)
				switch {
				case ctx.Err() != nil:
					return ctx.Err()
				case err == nil:
					votesFailures = 0
					setVotes(result.Ratings, read)
				case errors.Is(err, ErrBlocked):
					votesErr = fmt.Errorf("read votes: %w", err)
				default:
					if votesFailures++; votesFailures == maxFailures {
						votesErr = fmt.Errorf("read votes: %w", errRepeatedFailures)
					}
				}
			}
			if err := emit(result); err != nil {
				return err
			}
			if result.Status != Failed {
				failures = 0
			} else if failures++; failures == maxFailures {
				return errRepeatedFailures
			}
		}
		return votesErr
	}
}

func setVotes(ratings []Rating, votes []int) {
	for i := range ratings {
		if ratings[i].Kind == Audience {
			ratings[i].Votes = votes
		}
	}
}

// splitVotes reads the votes of each whole score, listed from best to lowest.
func splitVotes(rows []*html.Node, best, lowest int, scoreClass string, count func(row *html.Node) (int, bool)) ([]int, error) {
	if len(rows) != best-lowest+1 {
		return nil, errFormat
	}
	votes := make([]int, len(rows))
	for i, row := range rows {
		scores := withClass(row, scoreClass)
		read, ok := count(row)
		if len(scores) != 1 || textOf(scores[0]) != strconv.Itoa(best-i) || !ok {
			return nil, errFormat
		}
		votes[len(rows)-1-i] = read
	}
	return votes, nil
}

// preference orders the outcomes of a film that has several pages.
var preference = map[Status]int{NotFound: 1, Mismatch: 2, Unrated: 3, Failed: 4, Rated: 5}

// readPages keeps the page with the most votes: re-releases often get a second,
// nearly empty page. It also returns the votes a second page would split.
func readPages(ctx context.Context, film Film, fetch func(context.Context, string) ([]byte, error), parse func([]byte) (filmPage, error)) (Result, int, error) {
	best, votes, split := Result{TMDBID: film.TMDBID}, 0, 0
	for _, id := range film.SiteIDs[:min(len(film.SiteIDs), maxPagesPerFilm)] {
		result := Result{TMDBID: film.TMDBID, SiteID: id}
		var page filmPage
		body, err := fetch(ctx, id)
		if err == nil {
			page, err = parse(body)
		}
		if page.SiteID != "" {
			result.SiteID = page.SiteID
		}
		switch {
		case ctx.Err() != nil:
			return Result{}, 0, ctx.Err()
		case errors.Is(err, ErrBlocked):
			return Result{}, 0, err
		case errors.Is(err, ErrNotFound):
			result.Status = NotFound
		case err != nil:
			result.Status = Failed
		case !page.about(film):
			result.Status = Mismatch
		case len(page.Ratings) == 0:
			result.Status = Unrated
		default:
			result.Status, result.Ratings = Rated, page.Ratings
		}
		if preference[result.Status] > preference[best.Status] || result.Status == Rated && page.votes() > votes {
			best, votes, split = result, page.votes(), 0
			if result.Status == Rated {
				split = page.Split
			}
		}
	}
	return best, split, nil
}

// movieLD is the schema.org description of a film.
type movieLD struct {
	Type          string     `json:"@type"`
	Name          string     `json:"name"`
	DatePublished string     `json:"datePublished"`
	Duration      string     `json:"duration"`
	Directors     []personLD `json:"director"`
	Rating        *struct {
		Value looseNumber `json:"ratingValue"`
		Best  looseNumber `json:"bestRating"`
		Count looseNumber `json:"ratingCount"`
	} `json:"aggregateRating"`
}

type personLD struct {
	Name string `json:"name"`
}

// looseNumber accepts numbers written as strings.
type looseNumber float64

func (n *looseNumber) UnmarshalJSON(raw []byte) error {
	value, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	*n = looseNumber(value)
	return err
}

func (m movieLD) page() filmPage {
	page := filmPage{identity: identity{Titles: []string{html.UnescapeString(m.Name)}, Runtime: isoMinutes(m.Duration)}}
	for _, director := range m.Directors {
		page.Directors = append(page.Directors, html.UnescapeString(director.Name))
	}
	if year := leadingYear(m.DatePublished); year > 0 {
		page.Years = []int{year}
	}
	if m.Rating != nil && m.Rating.Count > 0 {
		page.Ratings = []Rating{{Kind: Audience, Score: float64(m.Rating.Value), Scale: int(m.Rating.Best), Count: int(m.Rating.Count)}}
	}
	return page
}

var (
	isoDuration  = regexp.MustCompile(`^PT(?:(\d{1,2})H)?(?:(\d{1,3})M)?`)
	yearPrefix   = regexp.MustCompile(`^(\d{4})(?:-|$)`)
	cdataComment = regexp.MustCompile(`/\*[^*]*\*/`)
)

func isoMinutes(value string) int {
	match := isoDuration.FindStringSubmatch(value)
	if match == nil {
		return 0
	}
	hours, _ := strconv.Atoi(match[1])
	minutes, _ := strconv.Atoi(match[2])
	return hours*60 + minutes
}

func leadingYear(value string) int {
	match := yearPrefix.FindStringSubmatch(value)
	if match == nil {
		return 0
	}
	year, _ := strconv.Atoi(match[1])
	return year
}

// structuredData returns the JSON-LD blocks of a page, without the comments some
// sites wrap them in.
func structuredData(root *html.Node) [][]byte {
	blocks := [][]byte{}
	for node := range root.Descendants() {
		if node.Type != html.ElementNode || node.Data != "script" || attribute(node, "type") != "application/ld+json" || node.FirstChild == nil {
			continue
		}
		raw := strings.TrimSpace(node.FirstChild.Data)
		if strings.HasPrefix(raw, "/*") {
			raw = strings.TrimSpace(cdataComment.ReplaceAllString(raw, ""))
		}
		if json.Valid([]byte(raw)) {
			blocks = append(blocks, []byte(raw))
		}
	}
	return blocks
}

func parseHTML(body []byte) (*html.Node, error) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, errFormat
	}
	return root, nil
}

func attribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

// withClass lists the elements below node that carry a class, in page order.
func withClass(node *html.Node, class string) []*html.Node {
	found := []*html.Node{}
	for child := range node.Descendants() {
		if child.Type != html.ElementNode {
			continue
		}
		for _, name := range strings.Fields(attribute(child, "class")) {
			if name == class {
				found = append(found, child)
				break
			}
		}
	}
	return found
}

// textOf joins the words of node with single spaces.
func textOf(node *html.Node) string {
	var text strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
			text.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}
