package mk2

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"messeances/api/internal/schedule"
)

type cinema struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Address     string `json:"address2"`
	City        string `json:"city"`
	ComplexSlug string `json:"complexSlug"`
}
type film struct {
	Slug        string `json:"slug"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Runtime     *int   `json:"runTime"`
	Poster      string `json:"graphicUrl"`
	Synopsis    string `json:"synopsis"`
	OpeningDate string `json:"openingDate"`
	Genres      []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Context struct {
		EventFilterType string `json:"eventFilterType"`
	} `json:"context"`
	// Selections is optional; its shape is not trusted.
	Selections json.RawMessage `json:"selections"`
	// Cast is optional evidence for TMDB matching; its shape is not trusted.
	Cast json.RawMessage `json:"cast"`
}

// directors reads the directors among the cast.
func (f film) directors() []string {
	var people []struct {
		Role string `json:"personType"`
		Name string `json:"displayName"`
	}
	if json.Unmarshal(f.Cast, &people) != nil {
		return nil
	}
	var names []string
	for _, person := range people {
		if person.Role == "Director" {
			names = append(names, person.Name)
		}
	}
	return schedule.SplitDirectors(names...)
}

// selections reads the house selections of a film, « Jeunesse »…
func (f film) selections() []schedule.SessionLabel {
	var rows []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(f.Selections, &rows) != nil {
		return nil
	}
	var labels []schedule.SessionLabel
	for _, row := range rows {
		labels = append(labels, schedule.HouseSelection(schedule.ProviderMK2, row.Name)...)
	}
	return labels
}

// eventFilterBelongsTo marks a catalog row listing a film inside an event
// context; the same film ID can also have a regular row.
const eventFilterBelongsTo = "BELONGS_TO"

type attribute struct {
	ShortName string `json:"shortName"`
}
type session struct {
	ID              string      `json:"id"`
	CinemaID        string      `json:"cinemaId"`
	SessionID       string      `json:"sessionId"`
	FilmID          string      `json:"filmId"`
	ScheduledFilmID string      `json:"scheduledFilmId"`
	ShowTime        string      `json:"showTime"`
	Attributes      []attribute `json:"attributes"`
}
type group struct {
	Cinema   cinema    `json:"cinema"`
	Film     film      `json:"film"`
	Sessions []session `json:"sessions"`
}
type sessionType struct {
	Groups []group `json:"sessionsByFilmAndCinema"`
}
type complex struct {
	Slug    string        `json:"slug"`
	Zipcode string        `json:"zipcode"`
	Cinemas []cinema      `json:"cinemas"`
	Types   []sessionType `json:"sessionsByType"`
}

func parseCatalog[T any](body []byte, op Operation) ([]T, error) {
	var envelope struct {
		Data []T `json:"data"`
	}
	if len(body) > MaxBodySize || json.Unmarshal(body, &envelope) != nil || envelope.Data == nil {
		return nil, payloadError(op)
	}
	return envelope.Data, nil
}
func parseComplex(body []byte, slug string) (complex, error) {
	var c complex
	if len(body) > MaxBodySize || json.Unmarshal(body, &c) != nil || c.Slug != slug || strings.TrimSpace(c.Zipcode) == "" || c.Cinemas == nil || c.Types == nil {
		return complex{}, payloadError(OperationComplex)
	}
	for _, typ := range c.Types {
		if typ.Groups == nil {
			return complex{}, payloadError(OperationComplex)
		}
		for _, g := range typ.Groups {
			if g.Sessions == nil {
				return complex{}, payloadError(OperationComplex)
			}
		}
	}
	return c, nil
}
func normalizeCinema(c cinema) (cinema, error) {
	c.Name, c.Address, c.City = strings.TrimSpace(c.Name), strings.TrimSpace(c.Address), strings.TrimSpace(c.City)
	if strings.EqualFold(c.City, "paris") {
		c.City = "Paris"
	}
	if !schedule.ValidMK2Identity("theater", c.ID) || !validComplexSlug(c.ComplexSlug) || c.Name == "" || c.Address == "" || c.City == "" {
		return cinema{}, payloadError(OperationCinemas)
	}
	if !strings.EqualFold(c.Name, "MK2") && !strings.HasPrefix(strings.ToUpper(c.Name), "MK2 ") {
		c.Name = "MK2 " + c.Name
	}
	return c, nil
}

var parisLocation = sync.OnceValues(func() (*time.Location, error) { return time.LoadLocation(schedule.Timezone) })

// parseOpeningDate returns the release day in Paris. mk2 sends midnight in
// Paris as a UTC instant, whose own date is the day before. Missing and
// malformed values leave the date empty.
func parseOpeningDate(value string) (string, error) {
	date, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", nil
	}
	location, err := parisLocation()
	if err != nil {
		return "", err
	}
	return date.In(location).Format(time.DateOnly), nil
}

func parseMovie(f film) (schedule.MovieRecord, error) {
	m := schedule.MovieRecord{Provider: schedule.ProviderMK2, ProviderID: f.ID, Slug: "mk2-film-" + f.ID, Title: strings.TrimSpace(f.Title), Overview: strings.TrimSpace(f.Synopsis), SourceDirectors: f.directors()}
	if !schedule.ValidMK2Identity("movie", f.ID) {
		return m, payloadError(OperationFilms)
	}
	if f.Slug != "" {
		raw := "https://www.mk2.com/film/" + f.Slug
		if schedule.ValidSourceMoviePageURL(schedule.ProviderMK2, f.ID, raw) {
			m.SourcePageURL = raw
		}
	}
	if f.Runtime != nil {
		m.RuntimeMinutes = *f.Runtime
		if _, ok := schedule.RuntimeDuration(m.RuntimeMinutes); !ok && m.RuntimeMinutes != 0 {
			return m, payloadError(OperationFilms)
		}
	}
	if schedule.ValidMK2PosterURL(f.Poster) && f.Poster == schedule.MK2PosterPrefix+f.ID {
		m.PosterURL = f.Poster
	}
	releaseDate, err := parseOpeningDate(f.OpeningDate)
	if err != nil {
		return m, payloadError(OperationFilms)
	}
	m.ReleaseDate = releaseDate
	seen := map[string]bool{}
	for _, g := range f.Genres {
		name := strings.TrimSpace(g.Name)
		if name != "" && len(name) <= 256 && !seen[name] {
			m.Genres = append(m.Genres, name)
			seen[name] = true
		}
	}
	sort.Strings(m.Genres)
	return m, nil
}

// Missing optional values complement each other. The first nonempty synopsis wins;
// Titles may differ only by case, preserving the first spelling. All other
// conflicting supplied values abort.
func mergeMovie(a, b schedule.MovieRecord) (schedule.MovieRecord, error) {
	if a.ProviderID == "" {
		return b, nil
	}
	if a.ProviderID != b.ProviderID {
		return a, payloadError(OperationFilms)
	}
	if a.Title != "" && b.Title != "" && !strings.EqualFold(a.Title, b.Title) {
		return a, payloadError(OperationFilms)
	}
	if a.Title == "" {
		a.Title = b.Title
	}
	for _, pair := range []struct {
		dst   *string
		value string
	}{{&a.PosterURL, b.PosterURL}, {&a.ReleaseDate, b.ReleaseDate}} {
		if *pair.dst != "" && pair.value != "" && *pair.dst != pair.value {
			return a, payloadError(OperationFilms)
		}
		if *pair.dst == "" {
			*pair.dst = pair.value
		}
	}
	// The live catalog can repeat a film with multiple native slug aliases.
	// Keep the first published route; slug aliases do not change film identity.
	if a.SourcePageURL == "" {
		a.SourcePageURL = b.SourcePageURL
	}
	if a.RuntimeMinutes != 0 && b.RuntimeMinutes != 0 && a.RuntimeMinutes != b.RuntimeMinutes {
		return a, payloadError(OperationFilms)
	}
	if a.RuntimeMinutes == 0 {
		a.RuntimeMinutes = b.RuntimeMinutes
	}
	if len(a.Genres) != 0 && len(b.Genres) != 0 && !reflect.DeepEqual(a.Genres, b.Genres) {
		return a, payloadError(OperationFilms)
	}
	if len(a.Genres) == 0 {
		a.Genres = b.Genres
	}
	if a.Overview == "" {
		a.Overview = b.Overview
	}
	if len(a.SourceDirectors) == 0 {
		a.SourceDirectors = b.SourceDirectors
	}
	return a, nil
}
func parseAttributes(attributes []attribute) (schedule.Language, string, schedule.Format, error) {
	tokens := map[string]bool{}
	formatOnly := true
	for _, a := range attributes {
		tokens[a.ShortName] = true
		switch a.ShortName {
		case "2D", "3D", "IMAX", "4DX":
		default:
			formatOnly = false
		}
	}
	var language schedule.Language
	var version string
	spokenVersions := 0
	for _, token := range []string{"VF", "VO", "VOF"} {
		if tokens[token] {
			spokenVersions++
		}
	}
	// A spoken version takes precedence over the provider's Muet token.
	silent := spokenVersions == 0 && tokens["Muet"] && !tokens["STFR"]
	// Some listings publish a projection format without a language or version.
	if spokenVersions > 1 || spokenVersions == 0 && !silent && !tokens["STFR"] && !formatOnly {
		return "", "", "", payloadError(OperationComplex)
	}
	switch {
	case silent:
		version = "Muet"
	case tokens["VF"]:
		language, version = schedule.LanguageVF, "VF"
		if tokens["STFR"] {
			language, version = "VFSTF", "VF+STFR"
		}
	case tokens["VO"]:
		language, version = schedule.LanguageVO, "VO"
		if tokens["STFR"] {
			language, version = schedule.LanguageVOSTFR, "VO+STFR"
		}
	case tokens["VOF"]:
		language, version = schedule.LanguageVO, "VOF"
		if tokens["STFR"] {
			language, version = schedule.LanguageVOSTFR, "VOF+STFR"
		}
	case tokens["STFR"]:
		language, version = schedule.LanguageVOSTFR, "VO+STFR"
		// Silent films can have French intertitles/subtitles. Keep that source
		// distinction while exposing the same subtitle filter as STFR alone.
		if tokens["Muet"] {
			version = "Muet+STFR"
		}
	}
	var format schedule.Format
	if tokens["2D"] {
		format = schedule.Format2D
	}
	if tokens["3D"] {
		format = schedule.Format3D
	}
	if tokens["2D"] && tokens["3D"] || tokens["IMAX"] && tokens["4DX"] {
		return "", "", "", payloadError(OperationComplex)
	}
	if tokens["IMAX"] {
		format = schedule.FormatIMAX
	}
	if tokens["4DX"] {
		format = schedule.Format4DX
	}
	if format == "" {
		return "", "", "", payloadError(OperationComplex)
	}
	return language, version, format, nil
}
