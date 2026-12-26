package enrichment

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/tmdb"
)

const reviewMetadataTTL = 30 * 24 * time.Hour

type PendingMatchFilter string

const (
	PendingMatchFilterUnresolved PendingMatchFilter = "unresolved"
	PendingMatchFilterRejected   PendingMatchFilter = "rejected"
	PendingMatchFilterMatched    PendingMatchFilter = "matched"
	// PendingMatchFilterNonFilm lists the undecided items that unresolved leaves
	// out, because their public page is not an ordinary film TMDB can identify.
	PendingMatchFilterNonFilm PendingMatchFilter = "non_film"
)

func (filter PendingMatchFilter) valid() bool {
	switch filter {
	case PendingMatchFilterUnresolved, PendingMatchFilterRejected, PendingMatchFilterMatched, PendingMatchFilterNonFilm:
		return true
	}
	return false
}

type ReviewStore interface {
	PendingMatches(context.Context, PendingMatchFilter, string, int, int) ([]PendingMatch, error)
	PendingMatchCount(context.Context, PendingMatchFilter, string) (int, error)
	NextPendingMatches(context.Context, PendingMatchFilter, int) (PendingMatchQueue, error)
	ReviewCandidate(context.Context, string, string, int64) (Candidate, int, error)
	ApproveReview(context.Context, string, string, int64, Metadata, int, time.Time) error
	RejectReview(context.Context, string, string, time.Time) error
	CorrectionSource(context.Context, string, string, int64, time.Time) (int, error)
	CorrectReview(context.Context, string, string, int64, time.Time, Metadata, int, time.Time) error
	UnmatchReview(context.Context, string, string, time.Time, time.Time) error
	MatchLocalMovieGroup(context.Context, int64, Metadata, time.Time) error
}

type ReviewService struct {
	store    ReviewStore
	provider interface {
		Details(context.Context, int64) (tmdb.Details, error)
	}
	now func() time.Time
}

func NewReviewService(store ReviewStore, provider interface {
	Details(context.Context, int64) (tmdb.Details, error)
}, now func() time.Time) *ReviewService {
	if now == nil {
		now = time.Now
	}
	return &ReviewService{store: store, provider: provider, now: now}
}

func (s *ReviewService) Pending(ctx context.Context, filter PendingMatchFilter, search string, limit, offset int) ([]PendingMatch, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("review service unavailable")
	}
	items, err := s.store.PendingMatches(ctx, filter, search, limit, offset)
	if err != nil {
		return nil, err
	}
	for itemIndex := range items {
		item := &items[itemIndex]
		if item.SourceProvider == SourceUGC {
			item.SourceDetailURL = ugcDetailURL(item.SourceMovieID)
		} else if item.SourceProvider == SourceMegarama && megaramaGlobalID.MatchString(item.SourceMovieID) {
			item.SourceDetailURL = "https://www.ticketingcine.com/film/" + item.SourceMovieID + ".html"
		} else if !validSourceIdentity(item.SourceProvider, item.SourceMovieID) || !schedule.ValidBookingURL(schedule.Provider(item.SourceProvider), item.SourceDetailURL, item.sourceShowingID, item.sourceTheaterID) {
			item.SourceDetailURL = ""
		}
		if !validSourcePosterURL(item.SourceProvider, item.SourcePosterURL) {
			item.SourcePosterURL = ""
		}
		for candidateIndex := range item.Candidates {
			candidate := &item.Candidates[candidateIndex]
			candidate.DetailURL = tmdbDetailURL(candidate.ID)
			if !validTMDBPosterURL(candidate.PosterURL) {
				candidate.PosterURL = ""
			}
		}
		if item.CurrentMatch != nil {
			item.CurrentMatch.DetailURL = tmdbDetailURL(item.CurrentMatch.ID)
			if !validTMDBPosterURL(item.CurrentMatch.PosterURL) {
				item.CurrentMatch.PosterURL = ""
			}
		}
	}
	return items, nil
}

// PendingCount is the number of movies Pending pages through.
func (s *ReviewService) PendingCount(ctx context.Context, filter PendingMatchFilter, search string) (int, error) {
	if s == nil || s.store == nil {
		return 0, fmt.Errorf("review service unavailable")
	}
	return s.store.PendingMatchCount(ctx, filter, search)
}

// PendingMatchQueue is the head of a review list, the films shown first at the
// top. Total is what PendingCount returns for the same list.
type PendingMatchQueue struct {
	Total int
	Items []QueuedMatch
}

// QueuedMatch is a pending movie reduced to what a link to it needs.
type QueuedMatch struct {
	SourceProvider  string     `json:"source_provider"`
	SourceMovieID   string     `json:"source_movie_id"`
	SourceTitle     string     `json:"source_title"`
	SourcePosterURL string     `json:"source_poster_url,omitempty"`
	StartTime       *time.Time `json:"start_time"`
	City            string     `json:"city,omitempty"`
}

// NextPending counts the undecided movies of a filter and returns the first
// ones to be shown.
func (s *ReviewService) NextPending(ctx context.Context, filter PendingMatchFilter, limit int) (PendingMatchQueue, error) {
	if s == nil || s.store == nil {
		return PendingMatchQueue{}, fmt.Errorf("review service unavailable")
	}
	queue, err := s.store.NextPendingMatches(ctx, filter, limit)
	if err != nil {
		return PendingMatchQueue{}, err
	}
	for i := range queue.Items {
		if item := &queue.Items[i]; !validSourcePosterURL(item.SourceProvider, item.SourcePosterURL) {
			item.SourcePosterURL = ""
		}
	}
	return queue, nil
}

func ugcDetailURL(sourceMovieID string) string {
	id, err := strconv.ParseInt(sourceMovieID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != sourceMovieID {
		return ""
	}
	result := (&url.URL{Scheme: "https", Host: "www.ugc.fr", Path: "/film.html", RawQuery: url.Values{"id": {sourceMovieID}}.Encode()}).String()
	if !validUGCDetailURL(result, sourceMovieID) {
		return ""
	}
	return result
}

func tmdbDetailURL(candidateID int64) string {
	if candidateID <= 0 {
		return ""
	}
	id := strconv.FormatInt(candidateID, 10)
	result := (&url.URL{Scheme: "https", Host: "www.themoviedb.org", Path: "/movie/" + id, RawQuery: url.Values{"language": {LocaleFrench}}.Encode()}).String()
	if !validTMDBDetailURL(result, id) {
		return ""
	}
	return result
}

func validUGCDetailURL(raw, sourceMovieID string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "www.ugc.fr" || parsed.User != nil || parsed.Path != "/film.html" || parsed.Fragment != "" {
		return false
	}
	query := parsed.Query()
	return len(query) == 1 && len(query["id"]) == 1 && query.Get("id") == sourceMovieID
}

func validTMDBDetailURL(raw, candidateID string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "www.themoviedb.org" || parsed.User != nil || parsed.Path != "/movie/"+candidateID || parsed.Fragment != "" {
		return false
	}
	query := parsed.Query()
	return len(query) == 1 && len(query["language"]) == 1 && query.Get("language") == LocaleFrench
}

func validUGCPosterURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || parsed.Scheme != "https" || parsed.User != nil || parsed.Fragment != "" || parsed.Host != strings.ToLower(parsed.Hostname()) || parsed.Path == "" {
		return false
	}
	host := parsed.Hostname()
	return host == "ugc.fr" || strings.HasSuffix(host, ".ugc.fr")
}

func validSourcePosterURL(provider, raw string) bool {
	if provider == SourceOcine {
		return raw == "" || schedule.ValidOcinePosterURL(raw)
	}
	if provider == SourceCinemovida {
		return raw == "" || schedule.ValidCinemovidaPosterURL(raw)
	}
	if provider == SourceCineode {
		return raw == "" || schedule.ValidCineodePosterURL(raw)
	}
	if provider == SourceMajestic {
		return raw == "" || schedule.ValidMajesticPosterURL(raw)
	}
	if provider == SourceCinewest {
		return raw == "" || schedule.ValidCinewestPosterURL(raw)
	}
	if provider == SourceGrandEcran {
		return raw == "" || schedule.ValidGrandEcranPosterURL(raw)
	}
	if provider == SourceNoeCinemas {
		return raw == "" || schedule.ValidNoeCinemasPosterURL(raw)
	}
	if provider == SourceVeo {
		return raw == "" || schedule.ValidVeoPosterURL(raw)
	}
	if provider == SourceMK2 {
		return raw == "" || schedule.ValidMK2PosterURL(raw)
	}
	if provider == SourceCineville {
		return raw == "" || schedule.ValidCinevillePosterURL(raw)
	}
	if provider == SourceMegarama {
		return raw == "" || schedule.ValidMegaramaPosterURL(raw)
	}
	if raw == "" {
		return true
	}
	if provider == SourceUGC {
		return validUGCPosterURL(raw)
	}
	parsed, err := url.Parse(raw)
	if provider == SourceKinepolis {
		return err == nil && len(raw) <= 4096 && parsed.Scheme == "https" && parsed.Host == "cdn.kinepolis.fr" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && strings.HasPrefix(parsed.Path, "/images/") && !strings.Contains(parsed.Path, "..")
	}
	if provider == SourceCGR {
		if err != nil || len(raw) > 4096 || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.RawPath != "" || parsed.Opaque != "" || parsed.ForceQuery || parsed.Path == "" || parsed.Path == "/" || hasPatheTraversalSegment(parsed.Path) || strings.Contains(parsed.Path, `\`) {
			return false
		}
		host := strings.ToLower(parsed.Hostname())
		return parsed.Host == host && (host == "acsta.net" || strings.HasSuffix(host, ".acsta.net"))
	}
	if provider != SourcePathe {
		// Providers without a legacy review rule use the schedule poster rules.
		return schedule.ValidProviderPosterURL(schedule.Provider(provider), raw)
	}
	if err != nil || len(raw) > 4096 || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.RawPath != "" || parsed.Opaque != "" || parsed.ForceQuery || parsed.Path == "" || parsed.Path == "/" || hasPatheTraversalSegment(parsed.Path) || strings.Contains(parsed.Path, `\`) {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return provider == SourcePathe && parsed.Host == host && (host == "pathe.fr" || strings.HasSuffix(host, ".pathe.fr"))
}

func hasPatheTraversalSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

func validTMDBPosterURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && len(raw) <= 4096 && parsed.Scheme == "https" && parsed.Host == "image.tmdb.org" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && strings.HasPrefix(parsed.Path, "/t/p/") && len(parsed.Path) > len("/t/p/") && !strings.Contains(parsed.Path, "..")
}

func validTMDBBackdropURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	suffix := strings.TrimPrefix(parsed.Path, "/t/p/w780/")
	return len(raw) <= 4096 && strings.HasPrefix(raw, "https://image.tmdb.org/t/p/w780/") && parsed.Scheme == "https" && parsed.Host == "image.tmdb.org" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && parsed.RawPath == "" && strings.HasPrefix(parsed.Path, "/t/p/w780/") && suffix != "" && !strings.HasPrefix(suffix, "/") && !strings.Contains(parsed.Path, "..") && !strings.Contains(parsed.Path, "\\")
}

func (s *ReviewService) Approve(ctx context.Context, sourceProvider, sourceMovieID string, candidateID int64) error {
	if s == nil || s.store == nil || candidateID <= 0 {
		return fmt.Errorf("review service unavailable")
	}
	if s.provider == nil {
		return ErrReviewUnavailable
	}
	_, sourceRuntime, err := s.store.ReviewCandidate(ctx, sourceProvider, sourceMovieID, candidateID)
	if err != nil {
		return err
	}
	details, err := s.provider.Details(ctx, candidateID)
	if err != nil {
		return fmt.Errorf("fetch reviewed movie metadata failed")
	}
	if details.ID != candidateID {
		return fmt.Errorf("reviewed movie metadata is invalid")
	}
	now := s.now().UTC()
	metadata := metadataFromDetails(details, 0, now)
	fallbackRuntime := 0
	if metadata.RuntimeMinutes == 0 {
		metadata.RuntimeMinutes = sourceRuntime
		fallbackRuntime = sourceRuntime
	}
	metadata.RefreshAfter = now.Add(reviewMetadataTTL)
	return s.store.ApproveReview(ctx, sourceProvider, sourceMovieID, candidateID, metadata, fallbackRuntime, now)
}

func (s *ReviewService) Reject(ctx context.Context, sourceProvider, sourceMovieID string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("review service unavailable")
	}
	return s.store.RejectReview(ctx, sourceProvider, sourceMovieID, s.now().UTC())
}

func (s *ReviewService) Correct(ctx context.Context, sourceProvider, sourceMovieID string, replacementID int64, expectedUpdatedAt time.Time) error {
	if s == nil || s.store == nil || replacementID <= 0 || expectedUpdatedAt.IsZero() {
		return fmt.Errorf("review service unavailable")
	}
	if s.provider == nil {
		return ErrReviewUnavailable
	}
	sourceRuntime, err := s.store.CorrectionSource(ctx, sourceProvider, sourceMovieID, replacementID, expectedUpdatedAt)
	if err != nil {
		return err
	}
	details, err := s.provider.Details(ctx, replacementID)
	if err != nil {
		return fmt.Errorf("fetch corrected movie metadata failed")
	}
	if details.ID != replacementID {
		return fmt.Errorf("corrected movie metadata is invalid")
	}
	now := s.now().UTC()
	metadata := metadataFromDetails(details, 0, now)
	fallbackRuntime := 0
	if metadata.RuntimeMinutes == 0 {
		metadata.RuntimeMinutes = sourceRuntime
		fallbackRuntime = sourceRuntime
	}
	metadata.RefreshAfter = now.Add(reviewMetadataTTL)
	return s.store.CorrectReview(ctx, sourceProvider, sourceMovieID, replacementID, expectedUpdatedAt, metadata, fallbackRuntime, now)
}

// Unmatch marks an already matched source movie as non-TMDB. expectedUpdatedAt
// is the item's updated_at, so a decision taken on a stale page conflicts.
func (s *ReviewService) Unmatch(ctx context.Context, sourceProvider, sourceMovieID string, expectedUpdatedAt time.Time) error {
	if s == nil || s.store == nil || expectedUpdatedAt.IsZero() {
		return fmt.Errorf("review service unavailable")
	}
	return s.store.UnmatchReview(ctx, sourceProvider, sourceMovieID, expectedUpdatedAt, s.now().UTC())
}

// MatchGroup turns a local movie group into a TMDB match, for a film TMDB
// listed after its sources were grouped. Every member is matched, those that
// left the schedule included, so the group's page joins the TMDB one whole.
func (s *ReviewService) MatchGroup(ctx context.Context, localMovieID string, tmdbID int64) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("review service unavailable")
	}
	id, err := ParseLocalMovieID(localMovieID)
	if err != nil {
		return err
	}
	if tmdbID <= 0 {
		return ErrLocalMovieInvalid
	}
	if s.provider == nil {
		return ErrReviewUnavailable
	}
	details, err := s.provider.Details(ctx, tmdbID)
	if err != nil {
		return fmt.Errorf("fetch local group metadata failed")
	}
	if details.ID != tmdbID {
		return fmt.Errorf("local group metadata is invalid")
	}
	now := s.now().UTC()
	metadata := metadataFromDetails(details, 0, now)
	metadata.RefreshAfter = now.Add(reviewMetadataTTL)
	return s.store.MatchLocalMovieGroup(ctx, id, metadata, now)
}
