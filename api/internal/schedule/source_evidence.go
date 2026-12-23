package schedule

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// maxSourceDirectors bounds the directors kept for one film.
const maxSourceDirectors = 16

// directorSeparator splits the names of a film's directors.
var directorSeparator = regexp.MustCompile(`(?i)[,;/&|]| et `)

// SplitDirectors splits lists of director names, "null" being a missing one.
func SplitDirectors(lists ...string) []string {
	var directors []string
	for _, list := range lists {
		for _, name := range directorSeparator.Split(list, -1) {
			name = strings.Join(strings.Fields(name), " ")
			if name != "" && !strings.EqualFold(name, "null") && len(directors) < maxSourceDirectors {
				directors = append(directors, name)
			}
		}
	}
	return directors
}

// DirectorNames decodes the directors a provider names, one text or a list. They
// are optional evidence for TMDB matching: anything else reads as none and
// never fails a payload.
type DirectorNames []string

func (d *DirectorNames) UnmarshalJSON(raw []byte) error {
	*d = nil
	var text string
	if json.Unmarshal(raw, &text) == nil {
		*d = SplitDirectors(text)
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		*d = SplitDirectors(list...)
	}
	return nil
}

// ProductionYear decodes the year a provider gives a film, a number or a text.
// Like DirectorNames, anything else reads as unknown, which is 0.
type ProductionYear int

func (y *ProductionYear) UnmarshalJSON(raw []byte) error {
	*y = 0
	text := string(raw)
	if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &text) != nil {
		return nil
	}
	if year, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && year >= 1888 && year <= 2100 {
		*y = ProductionYear(year)
	}
	return nil
}

// WithoutSourceEvidence returns m without what only serves TMDB matching. Two
// sites may credit a shared film differently, which is no conflict.
func (m MovieRecord) WithoutSourceEvidence() MovieRecord {
	m.SourceTMDBID, m.SourceAllocineID, m.SourceDirectors, m.SourceYear = 0, "", nil, 0
	return m
}
