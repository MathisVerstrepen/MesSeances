// Package scare reads the SCARE open programme of independent cinemas
// (datacinesindes.fr, Licence Ouverte) and publishes the configured cinemas.
// The dataset aggregates many ticketing platforms, so rows that cannot be
// mapped safely are skipped and counted instead of failing the snapshot.
package scare

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/liveshow"
	"messeances/api/internal/schedule"
)

var (
	// ErrShape reports a page that does not match the expected model.
	ErrShape = errors.New("invalid SCARE response structure")
	// ErrNoSources reports a synchronization without any configured cinema.
	ErrNoSources = errors.New("no SCARE source is configured")
)

var (
	localFilmID = regexp.MustCompile(`^[A-Za-z0-9]{1,40}$`)
	showID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)
	postalCode  = regexp.MustCompile(`^[0-9]{4,5}$`)
)

// Row is one showing of the dataset.
type Row struct {
	CinemaID   json.Number `json:"cineid"`
	Cinema     string      `json:"cinenom"`
	Address    string      `json:"cineadresse"`
	PostalCode string      `json:"cinecp"`
	City       string      `json:"cineville"`
	Latitude   *float64    `json:"_coords.lat"`
	Longitude  *float64    `json:"_coords.lon"`
	FilmID     string      `json:"filmid"`
	Title      string      `json:"filmtitle"`
	Duration   json.Number `json:"duree"`
	Storyline  string      `json:"filmstoryline"`
	Genres     string      `json:"filmgenre"`
	Poster     string      `json:"filmposter"`
	Director   string      `json:"filmdirector"`
	TMDBID     TMDBID      `json:"_donnees_imdb.id"`
	ShowID     string      `json:"showid"`
	Start      string      `json:"showstart"`
	End        string      `json:"showend"`
	Version    string      `json:"filmversion"`
	Audio      Audio       `json:"filmaudio"`
	BookingURL string      `json:"showurl"`
	Event      string      `json:"evenement"`
}

// Audio is the comma-separated list of audio flags ("ST,7.1"). A list holding
// only a channel layout may be published as a number (5.1), which reads as the
// same text. Any other type fails the page.
type Audio string

func (a *Audio) UnmarshalJSON(raw []byte) error {
	var number json.Number
	if len(raw) > 0 && raw[0] != '"' && json.Unmarshal(raw, &number) == nil {
		*a = Audio(number)
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	*a = Audio(text)
	return nil
}

// TMDBID is the TMDB movie the dataset attaches to a film. A missing or
// unreadable value reads as 0: it is optional evidence for TMDB matching and
// never fails a page.
type TMDBID int64

func (id *TMDBID) UnmarshalJSON(raw []byte) error {
	*id = 0
	if n, err := strconv.ParseInt(strings.Trim(string(raw), `"`), 10, 32); err == nil && n > 0 {
		*id = TMDBID(n)
	}
	return nil
}

// Page is one data-fair page.
type Page struct {
	Total   int    `json:"total"`
	Next    string `json:"next"`
	Results []Row  `json:"results"`
}

// DecodePage decodes a page and returns the cursor of the next one, or ""
// when it is the last page.
func DecodePage(body []byte) (Page, string, error) {
	var p Page
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	if decoder.Decode(&p) != nil || p.Results == nil || p.Total < 0 {
		return Page{}, "", ErrShape
	}
	if p.Next == "" || len(p.Results) == 0 {
		return p, "", nil
	}
	u, err := url.Parse(p.Next)
	if err != nil || u.Scheme != "https" || u.Host != "datacinesindes.fr" || !strings.HasPrefix(u.Path, "/data-fair/api/v1/datasets/") {
		return Page{}, "", ErrShape
	}
	after := u.Query().Get("after")
	if !cursor.MatchString(after) {
		return Page{}, "", ErrShape
	}
	return p, after, nil
}

// Clean collapses whitespace.
func Clean(value string) string { return strings.Join(strings.Fields(value), " ") }

// Text decodes the HTML entities some platforms leave in displayed fields
// ("L&rsquo;âge d&rsquo;or", "&#8211;") and collapses whitespace.
func Text(value string) string { return Clean(html.UnescapeString(value)) }

// ParseTime parses the dataset's ISO offsets, with or without a colon.
func ParseTime(value string, location *time.Location) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(layout, value); err == nil && t.Year() > 2000 {
			return t.In(location), true
		}
	}
	return time.Time{}, false
}

// Directors splits the director list, "null" being a missing one.
func Directors(raw string) []string {
	return schedule.SplitDirectors(Text(raw))
}

// PosterURL keeps a poster of a known image host, or "". The monnaie-services
// library publishes every poster as JPEG and as a lighter WebP: the WebP is the
// one the other connectors of that platform store.
func PosterURL(raw string) string {
	raw = Clean(raw)
	if path, ok := strings.CutSuffix(raw, ".jpg"); ok && schedule.ValidMegaramaPosterURL(path+".webp") {
		raw = path + ".webp"
	}
	if schedule.ValidScarePosterURL(raw) {
		return raw
	}
	return ""
}

// RuntimeMinutes reads a duration published in minutes by some platforms and
// in seconds by others. No feature runs past 400 minutes, so larger values are
// seconds; zero or invalid values are unknown.
func RuntimeMinutes(raw json.Number) int {
	n, err := strconv.Atoi(raw.String())
	switch {
	case err != nil || n <= 0:
		return 0
	case n > 400:
		return (n + 30) / 60
	default:
		return n
	}
}

// PostalCode restores the leading zero dropped by numeric exports.
func PostalCode(raw string) string {
	value := Clean(raw)
	if !postalCode.MatchString(value) {
		return ""
	}
	if len(value) == 4 {
		return "0" + value
	}
	return value
}

// MovieID scopes the cinema's film identifier, or a title digest when the
// platform publishes none. The digest reads the title as published, entities
// included, so identifiers stay stable across the entity decoding of Text.
func MovieID(cinema string, r Row) string {
	if id := Clean(r.FilmID); localFilmID.MatchString(id) {
		return cinema + "-" + id
	}
	sum := sha256.Sum256([]byte(strings.ToLower(Clean(r.Title))))
	return cinema + "-t" + hex.EncodeToString(sum[:8])
}

// ShowingID scopes the cinema's session identifier, or "" when invalid.
func ShowingID(cinema string, r Row) string {
	if id := Clean(r.ShowID); showID.MatchString(id) {
		return cinema + "-" + id
	}
	return ""
}

// Attributes maps the platform version and audio flags to the stored
// language and provider version. Silent films have no language; rows without
// version are unknown (both empty).
func Attributes(r Row) (schedule.Language, string, bool) {
	version := Clean(r.Version)
	audio := strings.ToUpper(string(r.Audio))
	subtitled := false
	for _, flag := range strings.FieldsFunc(audio, func(c rune) bool { return c == ',' || c == ' ' }) {
		if flag == "ST" || flag == "OCAP" {
			subtitled = true
		}
	}
	switch version {
	case "":
		return "", "", true
	case "VF", "VERSION_LOCAL", "VERSION_ORIGINAL_LOCAL":
		if subtitled {
			return schedule.LanguageVFSTF, version, true
		}
		return schedule.LanguageVF, version, true
	case "VO":
		if subtitled {
			return schedule.LanguageVOSTFR, version, true
		}
		return schedule.LanguageVO, version, true
	case "VOST", "VOSTF", "VERSION_ORIGINAL":
		return schedule.LanguageVOSTFR, version, true
	case "VERSION_MUET":
		return "", version, true
	default:
		return "", "", false
	}
}

// BookingURL keeps an absolute HTTPS booking link in canonical form, or "".
func BookingURL(raw string) string {
	if raw == "" || len(raw) > 2048 {
		return ""
	}
	if schedule.ValidScareBookingURL(raw) {
		return raw
	}
	return ""
}

// Labels reads the session labels of the event a cinema names. Many platforms
// repeat the film title there, which says nothing about the session.
func Labels(r Row) []schedule.SessionLabel {
	event := Text(r.Event)
	if liveshow.Normalize(event) == liveshow.Normalize(Text(r.Title)) {
		return nil
	}
	return schedule.NewSessionLabels(append(schedule.SessionLabelsFromText(event, ""), schedule.SelectionsFromText(event)...)...)
}

// Genres splits the comma-separated genre list. The dataset serializes a
// missing genre as the literal "null", which is dropped.
func Genres(raw string) []string {
	var genres []string
	for _, genre := range strings.Split(raw, ",") {
		if genre = Text(genre); genre != "" && !strings.EqualFold(genre, "null") && len(genres) < 8 {
			genres = append(genres, genre)
		}
	}
	return genres
}
