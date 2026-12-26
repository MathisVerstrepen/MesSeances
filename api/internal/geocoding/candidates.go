package geocoding

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	candidateLimit         = 5
	candidateSearchTimeout = 10 * time.Second
	minCandidateText       = 3
	maxCandidateText       = 200
)

// ReviewCandidate is an address found by IGN, offered to a person.
type ReviewCandidate struct {
	Label      string
	Score      float64
	Latitude   float64
	Longitude  float64
	PostalCode string
	City       string
	Type       string
	// SameCity is false when IGN names another town than the cinema's.
	SameCity bool
}

// Candidates searches the address of a cinema, or text when it is not empty.
// Nothing is saved.
func (s *ResolutionService) Candidates(ctx context.Context, provider, providerTheaterID, text string) ([]ReviewCandidate, error) {
	if s == nil || s.store == nil || s.provider == nil {
		return nil, ErrResolutionUnavailable
	}
	text = strings.Join(strings.Fields(text), " ")
	if !ValidProviderTheaterID(provider, providerTheaterID) || text != "" && !searchableText(text) {
		return nil, ErrResolutionInvalid
	}
	theater, err := s.store.Address(ctx, provider, providerTheaterID)
	if err != nil {
		return nil, err
	}
	searchCtx, cancel := context.WithTimeout(ctx, candidateSearchTimeout)
	defer cancel()
	query := Query{Text: text, Limit: candidateLimit}
	if text == "" {
		query.Address, query.PostalCode, query.City = theater.Address, theater.PostalCode, theater.City
	}
	found, err := s.search(searchCtx, query)
	if err == nil && len(found) == 0 && text == "" {
		// The source may give a wrong postal code: search without it.
		if fallback := strings.Join(strings.Fields(theater.Address+" "+theater.City), " "); searchableText(fallback) {
			found, err = s.search(searchCtx, Query{Text: fallback, Limit: candidateLimit})
		}
	}
	if err != nil {
		return nil, ErrCandidateSearch
	}
	return reviewCandidates(found, theater.City), nil
}

func (s *ResolutionService) search(ctx context.Context, query Query) ([]Candidate, error) {
	candidates, err := s.provider.Search(ctx, query)
	if errors.Is(err, ErrQueryRejected) {
		return nil, nil
	}
	return candidates, err
}

// searchableText mirrors what IGN accepts.
func searchableText(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	length := utf8.RuneCountInString(text)
	return length >= minCandidateText && length <= maxCandidateText && (unicode.IsLetter(first) || unicode.IsDigit(first))
}

func reviewCandidates(candidates []Candidate, city string) []ReviewCandidate {
	result := make([]ReviewCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		label := strings.TrimSpace(candidate.Label)
		if label == "" || !validCandidateCoordinates(candidate) || !candidate.HasScore || math.IsNaN(candidate.Score) || candidate.Score < 0 || candidate.Score > 1 {
			continue
		}
		result = append(result, ReviewCandidate{
			Label: label, Score: candidate.Score, Latitude: candidate.Latitude, Longitude: candidate.Longitude,
			PostalCode: strings.TrimSpace(candidate.PostalCode), City: strings.TrimSpace(candidate.City), Type: strings.TrimSpace(candidate.Type),
			SameCity: sameCity(city, candidate.City),
		})
	}
	slices.SortStableFunc(result, func(left, right ReviewCandidate) int { return cmp.Compare(right.Score, left.Score) })
	return result
}
