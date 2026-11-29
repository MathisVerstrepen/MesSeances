package tmdb

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

const maxPersonResults = 10

// SearchDirectors returns people TMDB primarily credits as directors.
func (c *Client) SearchDirectors(ctx context.Context, name string) ([]Person, error) {
	query := url.Values{"query": {name}, "language": {"fr-FR"}, "include_adult": {"false"}, "page": {"1"}}
	var response struct {
		Results []struct {
			ID                 int64  `json:"id"`
			Name               string `json:"name"`
			KnownForDepartment string `json:"known_for_department"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/3/search/person", query, &response); err != nil {
		return nil, err
	}
	result := make([]Person, 0, maxPersonResults)
	seen := map[int64]bool{}
	for _, item := range response.Results {
		if item.ID <= 0 {
			return nil, fmt.Errorf("tmdb person search response is invalid")
		}
		name := strings.Join(strings.Fields(item.Name), " ")
		if item.KnownForDepartment != "Directing" || seen[item.ID] || !readablePersonName(name) {
			continue
		}
		seen[item.ID] = true
		result = append(result, Person{ID: item.ID, Name: name})
		if len(result) == maxPersonResults {
			break
		}
	}
	return result, nil
}
