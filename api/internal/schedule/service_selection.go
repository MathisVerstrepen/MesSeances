package schedule

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MaxSelectedTheaters bounds the theaters of one timeline or slot search:
// their responses grow with every theater, up to the whole country.
const MaxSelectedTheaters = 100

// boundedTheaterIDs rejects a theater list too long for one response.
func boundedTheaterIDs(ids []string) error {
	if len(ids) > MaxSelectedTheaters {
		return invalid(fmt.Sprintf("Le paramètre theaters accepte au plus %d cinémas.", MaxSelectedTheaters))
	}
	return nil
}

const exclusiveScopesMessage = "Les paramètres city, theaters et near sont mutuellement exclusifs."

// exclusiveScopes reports a request that names its cinemas in several ways.
func exclusiveScopes(city string, ids []string, near *NearQuery) bool {
	return city != "" && (len(ids) > 0 || near != nil) || len(ids) > 0 && near != nil
}

func (s *Service) selectedTheaters(view *SnapshotView, ids []string) ([]int, error) {
	return s.selectTheaters(view, ids, "", true)
}

// selectTheaters skips the identifiers view.unknownTheaters reports: a cinema that
// leaves the catalog must not fail every request that still lists it. A list
// without a single known cinema stays an error.
func (s *Service) selectTheaters(view *SnapshotView, ids []string, city string, useDefault bool) ([]int, error) {
	if len(ids) > 0 {
		selected := make([]int, 0, len(ids))
		seen := make(map[int]bool, len(ids))
		for _, id := range ids {
			if id == "" {
				return nil, invalid("Le paramètre theaters contient un identifiant de cinéma vide.")
			}
			position, ok := view.theaterByID[id]
			if !ok {
				continue
			}
			if !seen[position] {
				seen[position] = true
				selected = append(selected, position)
			}
		}
		if len(selected) == 0 {
			return nil, invalid("Le paramètre theaters ne contient aucun identifiant de cinéma connu.")
		}
		sort.Ints(selected)
		return selected, nil
	}
	requestedCity := strings.TrimSpace(city)
	if useDefault && s.options.DefaultCity != "" {
		return view.positionsForCities(s.cityLookupValues(s.options.DefaultCity)), nil
	}
	if requestedCity == "" {
		return append([]int(nil), view.theaterPositions...), nil
	}
	return view.positionsForCities(s.cityLookupValues(requestedCity)), nil
}

// UnknownTheaters returns the requested identifiers missing from the current catalog.
func (s *Service) UnknownTheaters(ids []string) []string {
	return s.source.Snapshot().unknownTheaters(ids)
}

// unknownTheaters returns each identifier missing from the catalog once, in
// request order, or nil when every cinema is known.
func (view *SnapshotView) unknownTheaters(ids []string) []string {
	var unknown []string
	for _, id := range ids {
		if _, ok := view.theaterByID[id]; !ok && !slices.Contains(unknown, id) {
			unknown = append(unknown, id)
		}
	}
	return unknown
}

func (s *Service) cityLookupValues(requested string) []string {
	values := []string{requested}
	for alias, cities := range s.options.CityAliases {
		if !strings.EqualFold(alias, requested) {
			continue
		}
		for _, city := range cities {
			duplicate := false
			for _, value := range values {
				if strings.EqualFold(value, city) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				values = append(values, city)
			}
		}
	}
	return values
}

func (s *Service) parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, invalid("Le paramètre date est requis.")
	}
	parsed, err := time.ParseInLocation(dateLayout, value, s.location)
	if err != nil || parsed.Format(dateLayout) != value {
		return time.Time{}, invalid("Le paramètre date doit respecter le format YYYY-MM-DD.")
	}
	return parsed, nil
}

func (s *Service) parseServiceClock(date time.Time, value, parameter string) (time.Time, error) {
	if value == "" {
		return time.Time{}, invalid(fmt.Sprintf("Le paramètre %s est requis.", parameter))
	}
	if len(value) != 5 || value[2] != ':' {
		return time.Time{}, invalid(fmt.Sprintf("Le paramètre %s doit respecter le format HH:MM.", parameter))
	}
	hour, hourErr := strconv.Atoi(value[:2])
	minute, minuteErr := strconv.Atoi(value[3:])
	if hourErr != nil || minuteErr != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return time.Time{}, invalid(fmt.Sprintf("Le paramètre %s doit respecter le format HH:MM.", parameter))
	}
	if hour > 2 && hour < 8 || hour == 2 && minute > 0 {
		return time.Time{}, invalid(fmt.Sprintf("Le paramètre %s doit appartenir à la journée cinéma (08:00–02:00).", parameter))
	}
	if hour < 8 {
		date = date.AddDate(0, 0, 1)
	}
	return localTime(date, hour, minute).UTC(), nil
}

func validateLanguage(language Language) error {
	if language != LanguageAll && language != LanguageOriginal && language != LanguageVOF && language != LanguageVOSTFR && language != LanguageVF {
		return invalid("Le paramètre language doit être ALL, ORIGINAL, VOF, VOSTFR ou VF.")
	}
	return nil
}

func matchesLanguage(session, requested Language, originalLanguage string) bool {
	if requested == LanguageVOF {
		return originalLanguage == "fr" && (session == LanguageVF || session == LanguageVFSME || session == LanguageVFSTF)
	}
	if requested == LanguageOriginal {
		return session == LanguageVOSTFR || session == LanguageVO || originalLanguage == "fr" && (session == LanguageVF || session == LanguageVFSME || session == LanguageVFSTF)
	}
	return requested == LanguageAll || requested == session || requested == LanguageVF && (session == LanguageVFSME || session == LanguageVFSTF)
}

func validateSlotFormat(format Format) error {
	if format != "" && format != FormatAll && !validFormat(format) {
		return invalid("Le paramètre format doit être ALL, 2D, 3D, IMAX, DOLBY, SCREENX, LASER_ULTRA, 4DX, ICE ou INFINITY_VISION.")
	}
	return nil
}

func matchesFormat(session, requested Format) bool {
	return requested == "" || requested == FormatAll || requested == session
}
