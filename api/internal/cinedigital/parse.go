package cinedigital

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/schedule"
)

// ErrShape reports a response that does not match the Cine Office API.
var ErrShape = errors.New("invalid Ciné Digital response structure")

// The API also exposes internal sales and distribution data; only the fields
// below are ever decoded.

type ref struct {
	ID int64 `json:"id"`
}

type film struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Seconds   int    `json:"duration"`
	Poster    string `json:"posterpath"`
	Storyline string `json:"storyline"`
	// Allocine is the film's AlloCiné ID, evidence for TMDB matching.
	Allocine allocineID `json:"allocineid"`
	// Directors and Year are too. The year matters here: runtimes are often
	// provisional.
	Directors schedule.DirectorNames  `json:"director"`
	Year      schedule.ProductionYear `json:"filmyear"`
}

// allocineID is an optional AlloCiné film ID. A missing or unreadable value
// reads as empty and never fails a catalog.
type allocineID string

func (id *allocineID) UnmarshalJSON(raw []byte) error {
	*id = ""
	value := string(raw)
	if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &value) != nil {
		return nil
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n > 0 {
		*id = allocineID(strconv.FormatInt(n, 10))
	}
	return nil
}

type screen struct {
	ID     int64  `json:"id"`
	Label  string `json:"screenlabel"`
	Number int    `json:"screennumber"`
}

type option struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

type show struct {
	ID        int64  `json:"id"`
	Cinema    string `json:"cinemaid"`
	Film      ref    `json:"mediaid"`
	Screen    ref    `json:"screenid"`
	Start     string `json:"showtime"`
	End       string `json:"showend"`
	FirstPart int    `json:"firstpartduration"`
	Language  int64  `json:"languagemediaoptionsid"`
	ThreeD    bool   `json:"threed"`
	Comment   string `json:"showcomment"`
	School    bool   `json:"school"`
	Draft     bool   `json:"draft"`
	Canceled  bool   `json:"canceled"`
	Deleted   bool   `json:"deleted"`
	Options   []struct {
		Option ref `json:"mediaoptionsid"`
	} `json:"showsMediaoptionsCollection"`
}

// public reports whether the session is open to everyone.
func (s show) public() bool { return !s.School && !s.Draft && !s.Canceled && !s.Deleted }

// siteAccess reads the API token of a cinema's ticketing site and the host name
// of the API it opens. The site names that host only in a "cinemaid" tag, which
// is optional: without it the API has the name of the cinema.
func siteAccess(body []byte, cinema string) (api, token string, err error) {
	for tokens := html.NewTokenizer(bytes.NewReader(body)); ; {
		switch tokens.Next() {
		case html.ErrorToken:
			if !tokenPattern.MatchString(token) {
				return "", "", fmt.Errorf("%w: site token", ErrShape)
			}
			if api == "" {
				api = cinema
			}
			if !schedule.ValidCinedigitalIdentity("theater", api) {
				return "", "", fmt.Errorf("%w: site API", ErrShape)
			}
			return api, token, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := tokens.Token()
			name, content := "", ""
			for _, a := range tag.Attr {
				switch a.Key {
				case "name":
					name = a.Val
				case "content":
					content = a.Val
				}
			}
			if tag.Data != "meta" {
				continue
			}
			switch name {
			case "api_token":
				if token != "" && token != content {
					return "", "", fmt.Errorf("%w: site token", ErrShape)
				}
				token = content
			case "cinemaid":
				if api != "" && api != content {
					return "", "", fmt.Errorf("%w: site API", ErrShape)
				}
				api = content
			}
		}
	}
}

// decodeCatalog reads a catalog, indexed by the id of its rows.
func decodeCatalog[T any](body []byte, kind string, id func(T) int64) ([]T, map[int64]T, error) {
	var rows []T
	if err := json.Unmarshal(body, &rows); err != nil || rows == nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrShape, kind)
	}
	index := make(map[int64]T, len(rows))
	for _, row := range rows {
		if _, repeated := index[id(row)]; id(row) <= 0 || repeated {
			return nil, nil, fmt.Errorf("%w: %s identity", ErrShape, kind)
		}
		index[id(row)] = row
	}
	return rows, index, nil
}

func clean(value string) string {
	return strings.Join(strings.Fields(stdhtml.UnescapeString(value)), " ")
}

func movieRecord(cinema string, f film) (schedule.MovieRecord, bool) {
	id := cinema + "-" + strconv.FormatInt(f.ID, 10)
	m := schedule.MovieRecord{Provider: schedule.ProviderCinedigital, ProviderID: id, Slug: string(schedule.ProviderCinedigital) + "-film-" + id, Title: clean(f.Title), SourceAllocineID: string(f.Allocine), SourceDirectors: f.Directors, SourceYear: int(f.Year)}
	if f.Seconds > 0 {
		m.RuntimeMinutes = (f.Seconds + 30) / 60
	}
	if schedule.ValidCinedigitalPosterURL(f.Poster) {
		m.PosterURL = f.Poster
	}
	if overview := clean(f.Storyline); len(overview) <= 10000 {
		m.Overview = overview
	}
	return m, m.Title != ""
}

// attributes maps the options of a session. "VERSION_ORIGINAL" is the original
// version shown with French subtitles, "VERSION_ORIGINAL_LOCAL" a French film.
func attributes(s show, options map[int64]option) (schedule.Language, string, schedule.Format, bool) {
	flags := map[string]bool{}
	for _, o := range s.Options {
		flags[options[o.Option.ID].Label] = true
	}
	subtitled := flags["SUBTITLE_NORMAL"] || flags["SUBTITLE_OCAP"] || flags["SUBTITLE_CCAP"]
	version := options[s.Language].Label
	var language schedule.Language
	switch version {
	case "VERSION_ORIGINAL":
		language = schedule.LanguageVOSTFR
	case "VERSION_LOCAL", "VERSION_ORIGINAL_LOCAL":
		language = schedule.LanguageVF
		if subtitled {
			language = schedule.LanguageVFSTF
		}
	case "VOF":
		language = schedule.LanguageVO
		if subtitled {
			language = schedule.LanguageVOSTFR
		}
	case "VERSION_MUET":
	default:
		return "", "", "", false
	}
	format := schedule.Format2D
	switch {
	case flags["PICTURE_IMAX"]:
		format = schedule.FormatIMAX
	case flags["PICTURE_SCREENX"]:
		format = schedule.FormatScreenX
	case flags["PICTURE_INFINITYVISION"]:
		format = schedule.FormatInfinityVision
	case flags["PICTURE_3D"] || s.ThreeD:
		format = schedule.Format3D
	}
	return language, version, format, true
}

// roomName names the auditorium, unless the cinema has only one.
func roomName(s screen, screens int) string {
	label := clean(s.Label)
	switch {
	case screens < 2:
		return ""
	case label != "":
		return label
	case s.Number > 0:
		return "Salle " + strconv.Itoa(s.Number)
	default:
		return ""
	}
}

func parseTime(value string, location *time.Location) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05.999999999-0700", time.RFC3339Nano} {
		if t, err := time.Parse(layout, value); err == nil && t.Year() > 2000 {
			return t.In(location), true
		}
	}
	return time.Time{}, false
}
