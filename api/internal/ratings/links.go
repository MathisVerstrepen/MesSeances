package ratings

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	wikidataEndpoint = "https://query.wikidata.org/sparql"
	wikidataTimeout  = 90 * time.Second
)

// metadataColumn reads an identifier kept with the cached TMDB metadata.
func (d Dependencies) metadataColumn(column string) Links {
	return d.queryLinks(`SELECT provider_movie_id, `+pgx.Identifier{column}.Sanitize()+`::text FROM movie_metadata_cache
WHERE provider='tmdb' AND locale='fr-FR' AND `+pgx.Identifier{column}.Sanitize()+` IS NOT NULL AND provider_movie_id=ANY($1)`, nil)
}

// matchedSources reads the film IDs of cinema connectors already matched to
// TMDB, for the connectors that share the identifiers of the rating site.
func (d Dependencies) matchedSources(pattern string, providers ...string) Links {
	return d.queryLinks(`SELECT metadata_movie_id, source_movie_id FROM movie_matches
WHERE metadata_provider='tmdb' AND status='matched' AND metadata_movie_id=ANY($1) AND source_provider=ANY($2)`, regexp.MustCompile(pattern), providers)
}

// checkedPages reads the identifiers a site gave at earlier checks. Those equal
// to the TMDB ID are left out: that is how a site was once asked.
func (d Dependencies) checkedPages(source string) Links {
	return d.queryLinks(`SELECT tmdb_id, site_id FROM movie_rating_checks
WHERE tmdb_id=ANY($1) AND source=$2 AND status IN ('rated','unrated','failed') AND site_id<>tmdb_id::text`, nil, source)
}

func (d Dependencies) queryLinks(query string, pattern *regexp.Regexp, args ...any) Links {
	return func(ctx context.Context, tmdbIDs []int64) (map[int64][]string, error) {
		failed := errors.New("read rating identifiers failed")
		rows, err := d.Pool.Query(ctx, query, append([]any{tmdbIDs}, args...)...)
		if err != nil {
			return nil, failed
		}
		links := map[int64][]string{}
		var tmdbID int64
		var id string
		if _, err := pgx.ForEachRow(rows, []any{&tmdbID, &id}, func() error {
			if pattern == nil || pattern.MatchString(id) {
				links[tmdbID] = append(links[tmdbID], id)
			}
			return nil
		}); err != nil {
			return nil, failed
		}
		return links, nil
	}
}

// wikidata reads one identifier property of the films, in a single query.
func (d Dependencies) wikidata(property, pattern string) Links {
	return wikidataLinks(&http.Client{Timeout: wikidataTimeout}, wikidataEndpoint, property, regexp.MustCompile(pattern))
}

func wikidataLinks(client *http.Client, endpoint, property string, pattern *regexp.Regexp) Links {
	return func(ctx context.Context, tmdbIDs []int64) (map[int64][]string, error) {
		failed := errors.New("read rating identifiers from Wikidata failed")
		var values strings.Builder
		for _, id := range tmdbIDs {
			values.WriteString(`"` + strconv.FormatInt(id, 10) + `" `)
		}
		// P4947 is the TMDB movie ID. Direct claims leave deprecated statements out.
		query := "SELECT ?tmdb ?id WHERE { VALUES ?tmdb { " + values.String() + "} ?film wdt:P4947 ?tmdb ; wdt:" + property + " ?id }"
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(url.Values{"query": {query}}.Encode()))
		if err != nil {
			return nil, failed
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Accept", "text/csv")
		request.Header.Set("User-Agent", userAgent)
		response, err := client.Do(request)
		if err != nil {
			return nil, failed
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			return nil, failed
		}
		records, err := csv.NewReader(http.MaxBytesReader(nil, response.Body, maxResponseBytes)).ReadAll()
		if err != nil || len(records) == 0 || !slices.Equal(records[0], []string{"tmdb", "id"}) {
			return nil, failed
		}
		links := map[int64][]string{}
		for _, record := range records[1:] {
			tmdbID, err := strconv.ParseInt(record[0], 10, 64)
			if err == nil && pattern.MatchString(record[1]) {
				links[tmdbID] = append(links[tmdbID], record[1])
			}
		}
		return links, nil
	}
}
