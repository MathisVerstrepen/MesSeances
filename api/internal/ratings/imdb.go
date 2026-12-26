package ratings

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// IMDb publishes one file a day with the rating and vote count of every title.
// It is downloaded directly: the pages of the site refuse robots, the file does
// not. Film identifiers come from TMDB, so there is no page to check.

const (
	imdbFile       = "https://datasets.imdbws.com/title.ratings.tsv.gz"
	imdbHeader     = "tconst\taverageRating\tnumVotes"
	imdbTimeout    = 5 * time.Minute
	imdbMinTitles  = 1_000_000 // About 1,750,000 in December 2026.
	imdbMaxContent = 256 << 20 // About 30 MB in December 2026.
)

func imdb(deps Dependencies) (Source, error) {
	client := &http.Client{Timeout: imdbTimeout}
	return Source{
		Key: "imdb", Every: day,
		Links: []Links{deps.metadataColumn("imdb_id")},
		Extract: func(ctx context.Context, films []Film, emit func(Result) error) error {
			return extractIMDb(ctx, client, imdbFile, imdbMinTitles, films, emit)
		},
	}, nil
}

func extractIMDb(ctx context.Context, client *http.Client, file string, minTitles int, films []Film, emit func(Result) error) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, file, nil)
	if err != nil {
		return errors.New("IMDb file unavailable")
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		return errors.New("IMDb file unavailable")
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return ErrBlocked
	default:
		return fmt.Errorf("IMDb file unavailable: status %d", response.StatusCode)
	}
	found, err := readIMDb(response.Body, minTitles, films)
	if err != nil {
		return err
	}
	for _, film := range films {
		result := Result{TMDBID: film.TMDBID, SiteID: film.SiteIDs[0], Status: Unrated}
		if rating, rated := found[result.SiteID]; rated {
			result.Status, result.Ratings = Rated, []Rating{rating}
		}
		if err := emit(result); err != nil {
			return err
		}
	}
	return nil
}

func readIMDb(body io.Reader, minTitles int, films []Film) (map[string]Rating, error) {
	content, err := gzip.NewReader(body)
	if err != nil {
		return nil, errFormat
	}
	wanted := make(map[string]bool, len(films))
	for _, film := range films {
		wanted[film.SiteIDs[0]] = true
	}
	lines := bufio.NewScanner(io.LimitReader(content, imdbMaxContent))
	if !lines.Scan() || lines.Text() != imdbHeader {
		return nil, errFormat
	}
	found, titles := make(map[string]Rating, len(films)), 0
	for lines.Scan() {
		titles++
		id, values, _ := strings.Cut(lines.Text(), "\t")
		if !wanted[id] {
			continue
		}
		average, votes, _ := strings.Cut(values, "\t")
		score, scoreErr := strconv.ParseFloat(average, 64)
		count, countErr := strconv.Atoi(votes)
		if scoreErr != nil || countErr != nil {
			return nil, errFormat
		}
		found[id] = Rating{Kind: Audience, Score: score, Scale: 10, Count: count}
	}
	// A cut file would withdraw the rating of every film after the cut.
	if lines.Err() != nil || titles < minTitles {
		return nil, errors.New("incomplete IMDb file")
	}
	return found, nil
}
