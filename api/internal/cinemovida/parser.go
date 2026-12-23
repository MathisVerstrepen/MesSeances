package cinemovida

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/schedule"
)

func decodeJSON(body []byte, out any) error {
	if len(body) == 0 || len(body) > MaxResponseBytes {
		return fmt.Errorf("invalid JSON response size")
	}
	d := json.NewDecoder(bytes.NewReader(body))
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("malformed JSON response")
	}
	return nil
}

func parseCinemas(body []byte) ([]cinema, error) {
	var r struct {
		Data struct{ AllTheater struct{ Nodes []cinema } }
	}
	if err := decodeJSON(body, &r); err != nil {
		return nil, err
	}
	items := r.Data.AllTheater.Nodes
	if len(items) != 4 {
		return nil, fmt.Errorf("incomplete cinema census")
	}
	seen := map[string]bool{}
	for i := range items {
		c := &items[i]
		l := &c.PracticalInfo.Location
		c.Name = strings.TrimSpace(c.Name)
		l.Address, l.City, l.Zip = strings.TrimSpace(l.Address), strings.TrimSpace(l.City), strings.TrimSpace(l.Zip)
		if !schedule.ValidCinemovidaIdentity("theater", c.ID) || seen[c.ID] || c.TimeZone != schedule.Timezone || c.Name == "" || l.Address == "" || l.City == "" || l.Zip == "" {
			return nil, fmt.Errorf("invalid cinema metadata")
		}
		seen[c.ID] = true
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func sourceDate(raw string) (string, bool) {
	if len(raw) > 10 {
		if _, err := time.Parse(time.RFC3339, raw); err != nil {
			return "", false
		}
		raw = raw[:10]
	}
	d, err := time.Parse(time.DateOnly, raw)
	return raw, err == nil && d.Format(time.DateOnly) == raw
}

func parseProgram(body []byte, from string, location *time.Location) (map[string][]string, error) {
	var r programResponse
	if err := decodeJSON(body, &r); err != nil {
		return nil, err
	}
	if r.ScheduledDays == nil {
		return nil, fmt.Errorf("missing scheduled days")
	}
	for _, index := range [][]sourceID{r.MovieIDs.TitleAsc, r.MovieIDs.ReleaseAsc} {
		if index == nil {
			continue
		}
		seen := map[string]bool{}
		for _, raw := range index {
			id := string(raw)
			if !schedule.ValidCinemovidaIdentity("movie", id) || seen[id] {
				return nil, fmt.Errorf("invalid movie index")
			}
			seen[id] = true
		}
		for id := range r.ScheduledDays {
			if !seen[id] {
				return nil, fmt.Errorf("incomplete movie index")
			}
		}
	}
	result := map[string][]string{}
	for id, dates := range r.ScheduledDays {
		if !schedule.ValidCinemovidaIdentity("movie", id) || dates == nil {
			return nil, fmt.Errorf("invalid scheduled movie")
		}
		seen := map[string]bool{}
		for _, raw := range dates {
			date, valid := sourceDate(raw)
			if !valid {
				return nil, fmt.Errorf("invalid advertised date")
			}
			if _, err := time.ParseInLocation(time.DateOnly, date, location); err != nil {
				return nil, fmt.Errorf("invalid advertised date")
			}
			if date >= from && !seen[date] {
				result[id] = append(result[id], date)
				seen[date] = true
			}
		}
		sort.Strings(result[id])
	}
	return result, nil
}

// posterFocus is the crop focus point, in percent, that the source may append to
// a poster. The image is the same without it, and published posters carry no query.
var posterFocus = regexp.MustCompile(`\?coixp=[0-9]{1,3}&coiyp=[0-9]{1,3}$`)

func parseMovies(body []byte) (map[string]schedule.MovieRecord, error) {
	var items []movieResponse
	if err := decodeJSON(body, &items); err != nil {
		return nil, err
	}
	if items == nil {
		return nil, fmt.Errorf("missing movies")
	}
	result := map[string]schedule.MovieRecord{}
	for _, m := range items {
		id := string(m.ID)
		if !schedule.ValidCinemovidaIdentity("movie", id) || result[id].ProviderID != "" || strings.TrimSpace(m.Title) == "" {
			return nil, fmt.Errorf("invalid movie metadata")
		}
		runtime := 0
		// The source also uses zero for an unknown runtime (notably local
		// events). Keep its sessions, just as for a missing or null runtime.
		if m.Runtime != nil && *m.Runtime != 0 {
			runtime = *m.Runtime / 60
			if *m.Runtime <= 0 || runtime == 0 {
				return nil, fmt.Errorf("invalid movie runtime")
			}
			if _, valid := schedule.RuntimeDuration(runtime); !valid {
				return nil, fmt.Errorf("invalid movie runtime")
			}
		}
		poster, valid := schedule.CinemovidaSourcePosterURL(posterFocus.ReplaceAllString(m.Poster, ""))
		if !valid {
			return nil, fmt.Errorf("invalid movie poster")
		}
		genres := []string{}
		for _, genre := range m.Genres {
			genre = strings.TrimSpace(genre)
			if genre != "" && !slices.Contains(genres, genre) {
				genres = append(genres, genre)
			}
		}
		release := ""
		if m.ReleaseDate != "" {
			release, valid = sourceDate(m.ReleaseDate)
			if !valid {
				return nil, fmt.Errorf("invalid release date")
			}
		}
		result[id] = schedule.MovieRecord{Provider: schedule.ProviderCinemovida, ProviderID: id, Slug: "cinemovida-film-" + id, Title: strings.TrimSpace(m.Title), RuntimeMinutes: runtime, PosterURL: poster, Genres: genres, Overview: strings.TrimSpace(m.Synopsis), ReleaseDate: release, SourceDirectors: m.Directors}
	}
	return result, nil
}

type scheduleRange struct {
	from, through, calendarFrom, allowMissing string
}

func parseSchedule(body []byte, c cinema, program map[string][]string, movies map[string]schedule.MovieRecord, location *time.Location, window scheduleRange, unknown map[string]bool) ([]schedule.ShowtimeRecord, error) {
	var r scheduleResponse
	if err := decodeJSON(body, &r); err != nil {
		return nil, err
	}
	container, ok := r[c.ID]
	if !ok || len(r) != 1 || container.Schedule == nil {
		return nil, fmt.Errorf("incomplete schedule response")
	}
	for id, dates := range container.Schedule {
		if !schedule.ValidCinemovidaIdentity("movie", id) || dates == nil {
			return nil, fmt.Errorf("invalid schedule movie")
		}
		if _, ok := program[id]; !ok {
			return nil, errSnapshotChanged
		}
		for date := range dates {
			if parsed, valid := sourceDate(date); !valid || parsed != date {
				return nil, fmt.Errorf("invalid schedule date")
			}
			if !slices.Contains(program[id], date) {
				return nil, errSnapshotChanged
			}
		}
	}
	result := []schedule.ShowtimeRecord{}
	// The source identity is built from movie, start and tags, so two rooms
	// showing one version at the same time share it. Group records by it and
	// tell such sessions apart by their booking session.
	groups, sources := map[string][]int{}, map[string]string{}
	for id, dates := range program {
		m, ok := movies[id]
		if !ok {
			return nil, fmt.Errorf("unknown schedule movie")
		}
		for _, date := range dates {
			if date < window.from || date > window.through {
				continue
			}
			sessions := container.Schedule[id][date]
			if len(sessions) == 0 {
				// The leading source bucket is requested only for its possible
				// after-midnight sessions, not as an advertised past date.
				if date < window.calendarFrom {
					unknown[date] = true
					continue
				}
				if date == window.allowMissing {
					unknown[date] = true
					continue
				}
				return nil, errSnapshotChanged
			}
			for _, s := range sessions {
				start, valid := calendarStart(s.StartsAt, date, location)
				if !valid {
					return nil, fmt.Errorf("invalid calendar start")
				}
				// Past entries in the leading bucket can have expired ticketing.
				// Validate their date binding, but never publish or enrich them.
				if start.Format(time.DateOnly) < window.calendarFrom {
					continue
				}
				record, err := parseShowtime(s, c, m, date, location)
				if err != nil {
					return nil, err
				}
				duplicate := false
				for _, i := range groups[record.ID] {
					prior := result[i]
					// A repeat may carry other tags; the first labels stay.
					prior.Labels = record.Labels
					if bookingSession(prior.BookingURL) == bookingSession(record.BookingURL) {
						if !reflect.DeepEqual(prior, record) {
							return nil, fmt.Errorf("conflicting showtime identity")
						}
						duplicate = true
						break
					}
					if !sameSourceShowtime(prior, record) {
						return nil, fmt.Errorf("conflicting showtime identity")
					}
				}
				if duplicate {
					continue
				}
				groups[record.ID] = append(groups[record.ID], len(result))
				sources[record.ID] = s.ID
				result = append(result, record)
			}
		}
	}
	for plain, indexes := range groups {
		if len(indexes) < 2 {
			continue
		}
		sort.Slice(indexes, func(a, b int) bool {
			x, y := bookingSession(result[indexes[a]].BookingURL), bookingSession(result[indexes[b]].BookingURL)
			return len(x) < len(y) || len(x) == len(y) && x < y
		})
		// Booking sessions grow over time: the earliest one keeps the identity
		// published before another room was added at the same time.
		for _, i := range indexes[1:] {
			id := schedule.CinemovidaShowingID(c.ID, sources[plain]+"\x00"+bookingSession(result[i].BookingURL))
			result[i].ID, result[i].ProviderShowingID = "cinemovida-showing-"+id, id
		}
	}
	return result, nil
}

// bookingSession returns the numeric session of a validated booking URL.
func bookingSession(booking string) string {
	return booking[strings.LastIndexByte(booking, '/')+1:]
}

// sameSourceShowtime reports whether two records differ only by the room and
// booking that a shared source identity leaves out.
func sameSourceShowtime(a, b schedule.ShowtimeRecord) bool {
	a.Room, a.BookingURL, b.Room, b.BookingURL = "", "", "", ""
	return reflect.DeepEqual(a, b)
}

func parseShowtime(s showtimeResponse, c cinema, m schedule.MovieRecord, date string, location *time.Location) (schedule.ShowtimeRecord, error) {
	bad := func(message string) (schedule.ShowtimeRecord, error) {
		return schedule.ShowtimeRecord{}, fmt.Errorf("%s", message)
	}
	if strings.TrimSpace(s.ID) == "" || len(s.ID) > 4096 || strings.ContainsRune(s.ID, 0) {
		return bad("invalid showtime identity")
	}
	start, valid := calendarStart(s.StartsAt, date, location)
	if !valid {
		return bad("invalid calendar start")
	}
	language, version, err := normalizeVersion(s.Tags)
	if err != nil {
		return bad("unknown showtime language")
	}
	booking, count := "", 0
	for _, entry := range s.Data.Ticketing {
		if entry.Provider == "default" && entry.Type == "DESKTOP" {
			count++
			if len(entry.URLs) != 1 {
				return bad("invalid ticketing URL")
			}
			booking = entry.URLs[0]
		}
	}
	if count != 1 || !schedule.ValidCinemovidaBookingURL(booking, c.ID) {
		return bad("invalid ticketing URL")
	}
	room := ""
	if s.Screen != nil {
		room = strings.TrimSpace(s.Screen.Name)
	}
	id := schedule.CinemovidaShowingID(c.ID, s.ID)
	return schedule.ShowtimeRecord{Provider: schedule.ProviderCinemovida, ID: "cinemovida-showing-" + id, ProviderShowingID: id, TheaterID: "cinemovida-" + c.ID, ServiceDate: start.Format(time.DateOnly), Movie: m, StartTime: start, EndTime: start, Language: language, ProviderVersion: version, Format: normalizeFormat(s.Tags), Room: room, BookingURL: booking, Labels: boxoffice.SessionLabels(s.Tags)}, nil
}

func calendarStart(raw, bucket string, location *time.Location) (time.Time, bool) {
	start, valid := parseStartTime(raw, location)
	// Gatsby may use either the actual calendar date or the preceding
	// service-day bucket for starts before 03:00. Public dates stay calendar dates.
	previousBucket := start.Hour() < 3 && start.AddDate(0, 0, -1).Format(time.DateOnly) == bucket
	return start, valid && (start.Format(time.DateOnly) == bucket || previousBucket)
}

func parseStartTime(raw string, location *time.Location) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		local := t.In(location)
		return local, local.Format(time.RFC3339) == t.Format(time.RFC3339)
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, raw, location); err == nil && t.Format(layout) == raw {
			return t, true
		}
	}
	return time.Time{}, false
}

var languagePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,15}$`)

func normalizeVersion(tags []string) (schedule.Language, string, error) {
	available := map[string]bool{}
	for _, tag := range tags {
		available[strings.TrimSpace(tag)] = true
	}
	if available["Localization.Version.Original"] {
		return schedule.LanguageVOSTFR, "VOSTF", nil
	}
	if available["Localization.Language.French"] && available["Showtime.Accessibility.OpenCaption"] {
		return schedule.Language("VFSTF"), "VFSTF", nil
	}
	if available["Localization.Language.French"] || available["Showtime.Accessibility.Dubbed"] {
		return schedule.LanguageVF, "VF", nil
	}
	for _, tag := range tags {
		if value, ok := strings.CutPrefix(tag, "Localization.Language."); ok {
			value = strings.ToUpper(value)
			if value == "VOF" {
				if available["Showtime.Accessibility.OpenCaption"] {
					return schedule.LanguageVOSTFR, tag, nil
				}
				return schedule.LanguageVO, tag, nil
			}
			if value != "ALL" && value != "ORIGINAL" && languagePattern.MatchString(value) {
				return schedule.Language(value), value, nil
			}
		}
	}
	return "", "", fmt.Errorf("unknown language")
}

func normalizeFormat(tags []string) schedule.Format {
	for _, m := range []struct {
		tags   []string
		format schedule.Format
	}{
		{[]string{"Auditorium.Experience.IMAX", "Format.Projection.IMAX"}, schedule.FormatIMAX},
		{[]string{"Auditorium.Experience.MX4D"}, schedule.Format4DX},
		{[]string{"Format.Projection.3d"}, schedule.Format3D},
		{[]string{"Auditorium.Experience.DolbyAtmos", "Auditorium.Experience.DolbyCinema"}, schedule.FormatDolby},
	} {
		for _, tag := range tags {
			for _, wanted := range m.tags {
				if strings.EqualFold(tag, wanted) {
					return m.format
				}
			}
		}
	}
	return schedule.Format2D
}
