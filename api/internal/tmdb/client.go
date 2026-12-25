package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"messeances/api/internal/wikidata"
)

const (
	productionBaseURL = "https://api.themoviedb.org"
	maxResponseBytes  = 2 << 20
	maxRuntimeMinutes = 600
)

var ErrStop = errors.New("tmdb pass must stop")

var ErrNotFound = errors.New("tmdb movie not found")

type Candidate struct {
	ID            int64
	Title         string
	OriginalTitle string
	PosterURL     string
	ReleaseDate   string
}

type Details struct {
	// Adult is nil when the provider did not explicitly classify the movie.
	Adult               *bool
	ID                  int64
	IMDBID              string
	WikidataID          string
	MetacriticID        string
	MetacriticChecked   bool
	Title               string
	OriginalTitle       string
	OriginalLanguage    string
	Overview            string
	ReleaseDate         string
	PosterURL           string
	BackdropURL         string
	TrailerVFYouTubeKey string
	TrailerVOYouTubeKey string
	Runtime             int
	Genres              []string
	Directors           []Person
	// SpokenLanguages is empty when TMDB lists none or an unreadable one.
	SpokenLanguages []string
}

// Person is a TMDB person credited on a movie.
type Person struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

const (
	maxDirectors       = 16
	maxSpokenLanguages = 32
)

type video struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Language string `json:"iso_639_1"`
	Official bool   `json:"official"`
}

type movieDetailsResponse struct {
	ExternalIDs      json.RawMessage `json:"external_ids"`
	Translations     json.RawMessage `json:"translations"`
	Credits          json.RawMessage `json:"credits"`
	SpokenLanguages  json.RawMessage `json:"spoken_languages"`
	Adult            *bool           `json:"adult"`
	ID               int64           `json:"id"`
	IMDBID           string          `json:"imdb_id"`
	Title            string          `json:"title"`
	OriginalTitle    string          `json:"original_title"`
	OriginalLanguage string          `json:"original_language"`
	Overview         string          `json:"overview"`
	ReleaseDate      string          `json:"release_date"`
	PosterPath       string          `json:"poster_path"`
	BackdropPath     string          `json:"backdrop_path"`
	Runtime          int             `json:"runtime"`
	Genres           []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Videos struct {
		Results []video `json:"results"`
	} `json:"videos"`
}

type Config struct {
	HTTPClient      *http.Client
	BaseURL         string
	RequestInterval time.Duration
	Now             func() time.Time
	Sleep           func(context.Context, time.Duration) error
}

type Client struct {
	token        string
	http         *http.Client
	base         *url.URL
	interval     time.Duration
	now          func() time.Time
	sleep        func(context.Context, time.Duration) error
	mu           sync.Mutex
	nextStart    time.Time
	imageBase    string
	posterSize   string
	backdropSize string
}

func NewClient(token string) (*Client, error) {
	return NewClientWithConfig(token, Config{})
}

func NewClientWithConfig(token string, cfg Config) (*Client, error) {
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("tmdb credential is missing")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = productionBaseURL
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme != "https" && cfg.BaseURL == "" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("tmdb endpoint is invalid")
	}
	if cfg.BaseURL == "" && (base.Scheme != "https" || base.Host != "api.themoviedb.org") {
		return nil, fmt.Errorf("tmdb endpoint is invalid")
	}
	if cfg.BaseURL != "" && base.Hostname() != "127.0.0.1" && base.Hostname() != "localhost" && base.Hostname() != "::1" {
		return nil, fmt.Errorf("tmdb test endpoint is invalid")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	httpClient := *cfg.HTTPClient
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if cfg.RequestInterval == 0 {
		cfg.RequestInterval = 250 * time.Millisecond
	}
	if cfg.RequestInterval < 0 {
		return nil, fmt.Errorf("tmdb request interval is invalid")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = func(ctx context.Context, delay time.Duration) error {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-timer.C:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return &Client{token: token, http: &httpClient, base: base, interval: cfg.RequestInterval, now: cfg.Now, sleep: cfg.Sleep}, nil
}

func (c *Client) Search(ctx context.Context, title string) ([]Candidate, error) {
	query := url.Values{"query": {title}, "language": {"fr-FR"}, "region": {"FR"}, "include_adult": {"false"}, "page": {"1"}}
	var response struct {
		Results []struct {
			ID            int64  `json:"id"`
			Title         string `json:"title"`
			OriginalTitle string `json:"original_title"`
			PosterPath    string `json:"poster_path"`
			ReleaseDate   string `json:"release_date"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/3/search/movie", query, &response); err != nil {
		return nil, err
	}
	result := make([]Candidate, 0, min(20, len(response.Results)))
	for _, item := range response.Results {
		if len(result) == 20 {
			break
		}
		if item.ID <= 0 || !validText(item.Title, 1024) || !validText(item.OriginalTitle, 1024) {
			return nil, fmt.Errorf("tmdb search response is invalid")
		}
		candidate := Candidate{ID: item.ID, Title: item.Title, OriginalTitle: item.OriginalTitle}
		if item.ReleaseDate != "" {
			date, err := time.Parse(time.DateOnly, item.ReleaseDate)
			if err != nil || date.Format(time.DateOnly) != item.ReleaseDate {
				return nil, fmt.Errorf("tmdb search response is invalid")
			}
			candidate.ReleaseDate = item.ReleaseDate
		}
		if item.PosterPath != "" {
			posterURL, err := c.posterURL(ctx, item.PosterPath)
			if err != nil {
				return nil, err
			}
			candidate.PosterURL = posterURL
		}
		result = append(result, candidate)
	}
	return result, nil
}

func (c *Client) Details(ctx context.Context, id int64) (Details, error) {
	if id <= 0 {
		return Details{}, fmt.Errorf("tmdb movie ID is invalid")
	}
	var response movieDetailsResponse
	query := url.Values{
		"append_to_response":     {"videos,external_ids,translations,credits"},
		"include_video_language": {"fr"},
		"language":               {"fr-FR"},
	}
	if err := c.get(ctx, "/3/movie/"+strconv.FormatInt(id, 10), query, &response); err != nil {
		return Details{}, err
	}
	if !validMovieDetailsResponse(response, id) {
		return Details{}, fmt.Errorf("tmdb movie response is invalid")
	}
	if response.ReleaseDate != "" {
		if parsed, err := time.Parse("2006-01-02", response.ReleaseDate); err != nil || parsed.Format("2006-01-02") != response.ReleaseDate {
			return Details{}, fmt.Errorf("tmdb movie response is invalid")
		}
	}
	details := Details{ID: response.ID, IMDBID: response.IMDBID, Title: selectDisplayTitle(response), OriginalTitle: response.OriginalTitle, OriginalLanguage: response.OriginalLanguage, Overview: response.Overview, ReleaseDate: response.ReleaseDate, TrailerVFYouTubeKey: selectTrailerYouTubeKey(response.Videos.Results, "fr"), Runtime: response.Runtime, Genres: []string{}}
	// TMDB lists a few impossible runtimes (3445 minutes for a 1913 serial):
	// they are unknown, and must not block the films sharing the title.
	if details.Runtime > maxRuntimeMinutes {
		details.Runtime = 0
	}
	details.Adult = response.Adult
	details.Directors = selectDirectors(response.Credits)
	details.SpokenLanguages = selectSpokenLanguages(response.SpokenLanguages)
	var externalIDs struct {
		ID         *int64 `json:"id"`
		WikidataID string `json:"wikidata_id"`
	}
	// Appended external IDs omit their own ID; the validated top-level ID binds
	// this mapping to the requested movie. Reject any explicit numeric mismatch.
	if json.Unmarshal(response.ExternalIDs, &externalIDs) == nil && (externalIDs.ID == nil || *externalIDs.ID == id) && wikidata.ValidQID(externalIDs.WikidataID) {
		details.WikidataID = externalIDs.WikidataID
	}
	if response.OriginalLanguage != "" && response.OriginalLanguage != "fr" {
		var videosResponse struct {
			ID     int64 `json:"id"`
			Videos struct {
				Results []video `json:"results"`
			} `json:"videos"`
		}
		videoQuery := url.Values{
			"append_to_response":     {"videos"},
			"include_video_language": {response.OriginalLanguage},
			"language":               {"fr-FR"},
		}
		if err := c.get(ctx, "/3/movie/"+strconv.FormatInt(id, 10), videoQuery, &videosResponse); err != nil {
			return Details{}, err
		}
		if videosResponse.ID != id {
			return Details{}, fmt.Errorf("tmdb movie video response is invalid")
		}
		details.TrailerVOYouTubeKey = selectTrailerYouTubeKey(videosResponse.Videos.Results, response.OriginalLanguage)
		if details.TrailerVOYouTubeKey == details.TrailerVFYouTubeKey {
			details.TrailerVOYouTubeKey = ""
		}
	}
	for _, genre := range response.Genres {
		if !validText(genre.Name, 256) || len(details.Genres) == 32 {
			return Details{}, fmt.Errorf("tmdb movie response is invalid")
		}
		details.Genres = append(details.Genres, genre.Name)
	}
	if response.PosterPath != "" {
		posterURL, err := c.posterURL(ctx, response.PosterPath)
		if err != nil {
			return Details{}, err
		}
		details.PosterURL = posterURL
	}
	if response.BackdropPath != "" {
		backdropURL, err := c.backdropURL(ctx, response.BackdropPath)
		if err != nil {
			return Details{}, err
		}
		details.BackdropURL = backdropURL
	}
	return details, nil
}

func validMovieDetailsResponse(response movieDetailsResponse, expectedID int64) bool {
	return response.ID == expectedID &&
		(response.IMDBID == "" || validIMDBID(response.IMDBID)) &&
		validText(response.Title, 1024) &&
		validText(response.OriginalTitle, 1024) &&
		validOriginalLanguage(response.OriginalLanguage) &&
		response.Runtime >= 0 &&
		len(response.Overview) <= 10000
}

func selectDisplayTitle(response movieDetailsResponse) string {
	// TMDB can return original script when no French title exists. Do not
	// replace an existing Latin-script title, including numeric-only titles.
	if !strings.ContainsFunc(response.Title, func(character rune) bool {
		return unicode.IsLetter(character) && !unicode.In(character, unicode.Latin)
	}) {
		return response.Title
	}
	var translations struct {
		ID           *int64 `json:"id"`
		Translations []struct {
			Language string `json:"iso_639_1"`
			Country  string `json:"iso_3166_1"`
			Data     struct {
				Title string `json:"title"`
			} `json:"data"`
		} `json:"translations"`
	}
	// Translations are optional. Keep the validated French response when this
	// appended block is missing, malformed or explicitly belongs to another movie.
	if json.Unmarshal(response.Translations, &translations) != nil || translations.ID != nil && *translations.ID != response.ID {
		return response.Title
	}
	fallback := ""
	for _, translation := range translations.Translations {
		title := strings.TrimSpace(translation.Data.Title)
		if translation.Language != "en" || !readableTitle(title) {
			continue
		}
		if translation.Country == "US" {
			return title
		}
		if fallback == "" {
			fallback = title
		}
	}
	if fallback != "" {
		return fallback
	}
	return response.Title
}

// selectDirectors keeps credited directors in TMDB order. Credits are
// optional: a missing or malformed block yields no directors rather than
// rejecting otherwise valid movie details.
func selectDirectors(raw json.RawMessage) []Person {
	directors := []Person{}
	var credits struct {
		Crew []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Job  string `json:"job"`
		} `json:"crew"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &credits) != nil {
		return directors
	}
	seen := map[int64]bool{}
	for _, member := range credits.Crew {
		name := strings.Join(strings.Fields(member.Name), " ")
		if member.Job != "Director" || member.ID <= 0 || seen[member.ID] || !readablePersonName(name) {
			continue
		}
		seen[member.ID] = true
		directors = append(directors, Person{ID: member.ID, Name: name})
		if len(directors) == maxDirectors {
			break
		}
	}
	return directors
}

// selectSpokenLanguages reads the ISO 639-1 codes in TMDB order. A single
// unreadable entry yields none: a partial list would misname the languages.
func selectSpokenLanguages(raw json.RawMessage) []string {
	var spoken []struct {
		Code string `json:"iso_639_1"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &spoken) != nil || len(spoken) > maxSpokenLanguages {
		return []string{}
	}
	languages := make([]string, 0, len(spoken))
	for _, language := range spoken {
		if !ValidLanguageCode(language.Code) {
			return []string{}
		}
		if !slices.Contains(languages, language.Code) {
			languages = append(languages, language.Code)
		}
	}
	return languages
}

func readablePersonName(name string) bool {
	if !validText(name, 256) {
		return false
	}
	for _, character := range name {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func readableTitle(title string) bool {
	if !validText(title, 1024) {
		return false
	}
	hasText := false
	for _, character := range title {
		if unicode.IsControl(character) || unicode.IsLetter(character) && !unicode.In(character, unicode.Latin) {
			return false
		}
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			hasText = true
		}
	}
	return hasText
}

func selectTrailerYouTubeKey(videos []video, language string) string {
	unofficial := ""
	for _, candidate := range videos {
		if candidate.Language != language || candidate.Site != "YouTube" || candidate.Type != "Trailer" || !validYouTubeKey(candidate.Key) {
			continue
		}
		if candidate.Official {
			return candidate.Key
		}
		if unofficial == "" {
			unofficial = candidate.Key
		}
	}
	return unofficial
}

func validOriginalLanguage(value string) bool {
	return value == "" || ValidLanguageCode(value)
}

// ValidLanguageCode reports a lowercase two-letter language code.
func ValidLanguageCode(value string) bool {
	return len(value) == 2 && value[0] >= 'a' && value[0] <= 'z' && value[1] >= 'a' && value[1] <= 'z'
}

func validIMDBID(value string) bool {
	if len(value) < 9 || len(value) > 32 || !strings.HasPrefix(value, "tt") {
		return false
	}
	for _, character := range value[2:] {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func validYouTubeKey(value string) bool {
	if len(value) != 11 {
		return false
	}
	for _, character := range value {
		if character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func (c *Client) posterURL(ctx context.Context, path string) (string, error) {
	if len(path) < 2 || len(path) > 1024 || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "..") || strings.ContainsAny(path, "?#\\") {
		return "", fmt.Errorf("tmdb poster path is invalid")
	}
	base, posterSize, _, err := c.configuration(ctx)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base, "/") + "/" + posterSize + path, nil
}

func (c *Client) backdropURL(ctx context.Context, path string) (string, error) {
	if len(path) < 2 || len(path) > 1024 || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "..") || strings.ContainsAny(path, "%?#\\") {
		return "", fmt.Errorf("tmdb backdrop path is invalid")
	}
	base, _, backdropSize, err := c.configuration(ctx)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base, "/") + "/" + backdropSize + path, nil
}

func (c *Client) configuration(ctx context.Context) (string, string, string, error) {
	c.mu.Lock()
	if c.imageBase != "" {
		base, posterSize, backdropSize := c.imageBase, c.posterSize, c.backdropSize
		c.mu.Unlock()
		return base, posterSize, backdropSize, nil
	}
	c.mu.Unlock()
	var response struct {
		Images struct {
			SecureBaseURL string   `json:"secure_base_url"`
			PosterSizes   []string `json:"poster_sizes"`
			BackdropSizes []string `json:"backdrop_sizes"`
		} `json:"images"`
	}
	if err := c.get(ctx, "/3/configuration", nil, &response); err != nil {
		return "", "", "", err
	}
	parsed, err := url.Parse(response.Images.SecureBaseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "image.tmdb.org" || parsed.User != nil || parsed.Path != "/t/p/" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", "", fmt.Errorf("tmdb image configuration is invalid")
	}
	posterFound := false
	for _, size := range response.Images.PosterSizes {
		if size == "w500" {
			posterFound = true
			break
		}
	}
	backdropFound := false
	for _, size := range response.Images.BackdropSizes {
		if size == "w780" {
			backdropFound = true
			break
		}
	}
	if !posterFound || !backdropFound {
		return "", "", "", fmt.Errorf("tmdb image configuration is invalid")
	}
	c.mu.Lock()
	c.imageBase, c.posterSize, c.backdropSize = response.Images.SecureBaseURL, "w500", "w780"
	c.mu.Unlock()
	return response.Images.SecureBaseURL, "w500", "w780", nil
}

type transientRequestError struct{}

func (*transientRequestError) Error() string { return "tmdb request failed" }

// Retry only temporary I/O and server failures, preserving pacing and immediate
// stop on authentication/rate-limit responses. No response body enters errors.
func (c *Client) get(ctx context.Context, path string, query url.Values, destination any) error {
	for attempt := 0; ; attempt++ {
		err := c.getOnce(ctx, path, query, destination)
		var transient *transientRequestError
		if attempt == 2 || !errors.As(err, &transient) {
			return err
		}
		if err := c.sleep(ctx, 250*time.Millisecond<<attempt); err != nil {
			return fmt.Errorf("tmdb request canceled: %w", err)
		}
	}
}

func (c *Client) getOnce(ctx context.Context, path string, query url.Values, destination any) error {
	if err := c.pace(ctx); err != nil {
		return fmt.Errorf("tmdb request canceled: %w", err)
	}
	endpoint := *c.base
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + path
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("tmdb request failed")
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("tmdb request canceled: %w", ctx.Err())
		}
		return &transientRequestError{}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests {
		return ErrStop
	}
	if response.StatusCode == 500 || response.StatusCode == 502 || response.StatusCode == 503 || response.StatusCode == 504 {
		return &transientRequestError{}
	}
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusNotFound {
			return ErrNotFound
		}
		return fmt.Errorf("tmdb request failed")
	}
	reader := io.LimitReader(response.Body, maxResponseBytes+1)
	body, err := io.ReadAll(reader)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("tmdb request canceled: %w", ctx.Err())
		}
		return &transientRequestError{}
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("tmdb response is invalid")
	}
	if err := json.Unmarshal(body, destination); err != nil {
		return fmt.Errorf("tmdb response is invalid")
	}
	return nil
}

func (c *Client) pace(ctx context.Context) error {
	c.mu.Lock()
	now := c.now()
	delay := c.nextStart.Sub(now)
	if delay < 0 {
		delay = 0
	}
	c.nextStart = now.Add(delay).Add(c.interval)
	c.mu.Unlock()
	if delay == 0 {
		return nil
	}
	return c.sleep(ctx, delay)
}

func validText(value string, maximum int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= maximum
}
