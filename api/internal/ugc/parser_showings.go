package ugc

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/schedule"
)

const emptyFilmBlockID = "bloc-showing-film-"

type ParseReason string

const (
	ParseReasonDocumentParse                         ParseReason = "document_parse"
	ParseReasonTimezoneUnavailable                   ParseReason = "timezone_unavailable"
	ParseReasonInvalidServiceDate                    ParseReason = "invalid_service_date"
	ParseReasonShowingAttributesMissingOrConflicting ParseReason = "showing_attributes_missing_or_conflicting"
	ParseReasonConflictingDuplicateShowing           ParseReason = "conflicting_duplicate_showing"
	ParseReasonUnrecognizedShowingsDocument          ParseReason = "unrecognized_showings_document"
	ParseReasonFilmIdentityConflict                  ParseReason = "film_identity_conflict"
	ParseReasonFilmTitleMissing                      ParseReason = "film_title_missing"
	ParseReasonFilmTitleConflicting                  ParseReason = "film_title_conflicting"
	ParseReasonFilmRuntimeMissing                    ParseReason = "film_runtime_missing"
	ParseReasonInvalidFilmRuntime                    ParseReason = "invalid_film_runtime"
	ParseReasonUnrecognizedShowingOwnership          ParseReason = "unrecognized_showing_ownership"
	ParseReasonInvalidFilmDetailLink                 ParseReason = "invalid_film_detail_link"
	ParseReasonUnknownShowingVersion                 ParseReason = "unknown_showing_version"
	ParseReasonInvalidShowingHour                    ParseReason = "invalid_showing_hour"
	ParseReasonShowingOutsideCinemaDay               ParseReason = "showing_outside_cinema_day"
	ParseReasonInvalidShowingDate                    ParseReason = "invalid_showing_date"
	ParseReasonUnknownShowingFormat                  ParseReason = "unknown_showing_format"
	ParseReasonShowingEndMissingOrConflicting        ParseReason = "showing_end_missing_or_conflicting"
	ParseReasonInvalidShowingEnd                     ParseReason = "invalid_showing_end"
	ParseReasonUnknown                               ParseReason = "unknown"
)

type showingsParseError struct {
	reason ParseReason
	cause  error
}

func (e *showingsParseError) Error() string { return e.cause.Error() }
func (e *showingsParseError) Unwrap() error { return e.cause }

func newShowingsParseError(reason ParseReason, cause error) error {
	if cause == nil {
		cause = errors.New("showings parse failed")
	}
	return &showingsParseError{reason: safeParseReason(reason), cause: cause}
}

func showingsParseFailure(reason ParseReason, message string) error {
	return newShowingsParseError(reason, errors.New(message))
}

func parseReasonFromError(err error) ParseReason {
	var parseErr *showingsParseError
	if errors.As(err, &parseErr) {
		return safeParseReason(parseErr.reason)
	}
	return ParseReasonUnknown
}

func safeParseReason(reason ParseReason) ParseReason {
	switch reason {
	case ParseReasonDocumentParse, ParseReasonTimezoneUnavailable, ParseReasonInvalidServiceDate,
		ParseReasonShowingAttributesMissingOrConflicting, ParseReasonConflictingDuplicateShowing,
		ParseReasonUnrecognizedShowingsDocument, ParseReasonFilmIdentityConflict, ParseReasonFilmTitleMissing,
		ParseReasonFilmTitleConflicting, ParseReasonFilmRuntimeMissing, ParseReasonInvalidFilmRuntime,
		ParseReasonUnrecognizedShowingOwnership, ParseReasonInvalidFilmDetailLink, ParseReasonUnknownShowingVersion,
		ParseReasonInvalidShowingHour, ParseReasonShowingOutsideCinemaDay, ParseReasonInvalidShowingDate,
		ParseReasonUnknownShowingFormat, ParseReasonShowingEndMissingOrConflicting, ParseReasonInvalidShowingEnd,
		ParseReasonUnknown:
		return reason
	default:
		return ParseReasonUnknown
	}
}

var blockPattern = regexp.MustCompile(`^bloc-showing-film-([1-9][0-9]*)$`)
var runtimePattern = regexp.MustCompile(`\(([0-9]+)h([0-9]{1,2})?\)`)
var sluggedFilmPathPattern = regexp.MustCompile(`^film_(.+)_([1-9][0-9]*)\.html$`)
var showingEndPattern = regexp.MustCompile(`^\(fin (([01][0-9]|2[0-3]):[0-5][0-9])\)$`)

var (
	parisLocationOnce sync.Once
	parisLocation     *time.Location
	parisLocationErr  error
)

func scheduleLocation() (*time.Location, error) {
	parisLocationOnce.Do(func() {
		parisLocation, parisLocationErr = time.LoadLocation(schedule.Timezone)
	})
	return parisLocation, parisLocationErr
}

type showingsParseCache struct {
	elements map[*html.Node][]*html.Node
	buttons  map[*html.Node][]*html.Node
	rooms    map[*html.Node]*html.Node
	formats  map[*html.Node]*html.Node
	texts    map[*html.Node]string
}

func newShowingsParseCache() *showingsParseCache {
	return &showingsParseCache{
		elements: make(map[*html.Node][]*html.Node),
		buttons:  make(map[*html.Node][]*html.Node),
		rooms:    make(map[*html.Node]*html.Node),
		formats:  make(map[*html.Node]*html.Node),
		texts:    make(map[*html.Node]string),
	}
}

func (cache *showingsParseCache) descendantElements(node *html.Node) []*html.Node {
	if cached, ok := cache.elements[node]; ok {
		return cached
	}
	nodes := descendants(node, func(candidate *html.Node) bool { return candidate.Type == html.ElementNode })
	cache.elements[node] = nodes
	return nodes
}

func (cache *showingsParseCache) descendantButtons(node *html.Node) []*html.Node {
	if cached, ok := cache.buttons[node]; ok {
		return cached
	}
	buttons := descendants(node, func(candidate *html.Node) bool {
		return candidate.Type == html.ElementNode && candidate.Data == "button"
	})
	cache.buttons[node] = buttons
	return buttons
}

func (cache *showingsParseCache) firstDescendantWithClass(node *html.Node, class string) *html.Node {
	values := cache.rooms
	if class == "screening-2D3D" {
		values = cache.formats
	}
	if cached, ok := values[node]; ok {
		return cached
	}
	var found *html.Node
	walk(node, func(candidate *html.Node) {
		if found == nil && candidate != node && candidate.Type == html.ElementNode && hasClass(candidate, class) {
			found = candidate
		}
	})
	values[node] = found
	return found
}

func (cache *showingsParseCache) text(node *html.Node) string {
	if cached, ok := cache.texts[node]; ok {
		return cached
	}
	value := text(node)
	cache.texts[node] = value
	return value
}

func ParseShowings(r io.Reader, cinema Cinema, serviceDate string) ([]schedule.ShowtimeRecord, error) {
	records, _, err := parseShowings(r, cinema, serviceDate)
	return records, err
}

// showingsPage tells how much of a page its records cover.
type showingsPage struct {
	// complete is false when the page lists showings the records lack.
	complete bool
	// outsideDay counts the showings left out because they start between 02:01
	// and 07:59, when no cinema is open: UGC typos whose real time is unknown.
	outsideDay int
}

func parseShowings(r io.Reader, cinema Cinema, serviceDate string) ([]schedule.ShowtimeRecord, showingsPage, error) {
	var page showingsPage
	records, err := parseShowingsPage(r, cinema, serviceDate, &page)
	if err != nil {
		return nil, showingsPage{}, err
	}
	return records, page, nil
}

func parseShowingsPage(r io.Reader, cinema Cinema, serviceDate string, page *showingsPage) ([]schedule.ShowtimeRecord, error) {
	root, err := html.Parse(io.LimitReader(r, 8<<20))
	if err != nil {
		return nil, newShowingsParseError(ParseReasonDocumentParse, fmt.Errorf("parse showings: %w", err))
	}
	cache := newShowingsParseCache()
	derivedFilmIDs, identitylessPackages, err := classifyEmptyFilmBlocks(root, cache)
	if err != nil {
		return nil, err
	}
	if err := validateShowingOwnership(root, cache, derivedFilmIDs, identitylessPackages); err != nil {
		return nil, err
	}
	page.complete = len(identitylessPackages) == 0 && !strings.Contains(strings.ToLower(cache.text(root)), "prochaine séance")
	location, err := scheduleLocation()
	if err != nil {
		return nil, newShowingsParseError(ParseReasonTimezoneUnavailable, err)
	}
	date, err := time.ParseInLocation("2006-01-02", serviceDate, location)
	if err != nil {
		return nil, showingsParseFailure(ParseReasonInvalidServiceDate, "invalid service date")
	}
	records := []schedule.ShowtimeRecord{}
	byID := map[string]schedule.ShowtimeRecord{}
	walk(root, func(block *html.Node) {
		if err != nil || block.Type != html.ElementNode {
			return
		}
		if identitylessPackages[block] {
			return
		}
		filmID, ok := showingBlockFilmID(block, derivedFilmIDs)
		if !ok {
			return
		}
		buttons, malformedStructure := showingCandidates(block, cache)
		if malformedStructure {
			err = showingsParseFailure(ParseReasonShowingAttributesMissingOrConflicting, "showing required attribute missing or conflicting")
			return
		}
		if len(buttons) == 0 {
			return
		}
		title, runtime, poster, metaErr := parseMovieBlock(block, filmID, cinema.ProviderID, cache)
		if metaErr != nil {
			err = metaErr
			return
		}
		selection, directors := blockSelection(block, cache), blockDirectors(block, cache)
		for _, button := range buttons {
			record, buttonErr := parseShowingButton(button, cinema.ProviderID, filmID, serviceDate, date, location, title, runtime, poster, cache)
			if parseReasonFromError(buttonErr) == ParseReasonShowingOutsideCinemaDay {
				page.outsideDay++
				page.complete = false
				continue
			}
			if buttonErr != nil {
				err = buttonErr
				return
			}
			if previous, exists := byID[record.ID]; exists {
				if fmt.Sprintf("%#v", previous) != fmt.Sprintf("%#v", record) {
					err = showingsParseFailure(ParseReasonConflictingDuplicateShowing, "conflicting duplicate showing")
				}
				continue
			}
			byID[record.ID] = record
			// Set after the comparison: neither a tag nor a credit makes two
			// showings differ.
			record.Labels = selection
			record.Movie.SourceDirectors = directors
			records = append(records, record)
		}
	})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 && page.outsideDay == 0 && !hasEmptyScheduleMarker(root) {
		page.complete = false
		if hasOnlyIdentitylessPackageBlocks(root, identitylessPackages) {
			return records, nil
		}
		nextSessionOnly, validationErr := validateNextSessionOnly(root, cinema.ProviderID, date, location, cache)
		if validationErr != nil {
			return nil, newShowingsParseError(ParseReasonUnrecognizedShowingsDocument, validationErr)
		}
		if !nextSessionOnly {
			return nil, showingsParseFailure(ParseReasonUnrecognizedShowingsDocument, "unrecognized showings document")
		}
	}
	sort.Slice(records, func(i, j int) bool {
		if !records[i].StartTime.Equal(records[j].StartTime) {
			return records[i].StartTime.Before(records[j].StartTime)
		}
		return records[i].ID < records[j].ID
	})
	return records, nil
}

func parseMovieBlock(block *html.Node, filmID, cinemaID string, cache *showingsParseCache) (string, int, string, error) {
	var canonicalTitles, legacyTitles []string
	poster := ""
	for _, node := range cache.descendantElements(block) {
		if node.Data == "a" {
			if isCanonicalFilmHeading(node) {
				if err := validateCanonicalFilmHref(attr(node, "href"), filmID, cinemaID); err != nil {
					return "", 0, "", err
				}
				if dataFilm := attrAny(node, "data-film", "data-film-id"); dataFilm != "" && dataFilm != filmID {
					return "", 0, "", showingsParseFailure(ParseReasonFilmIdentityConflict, "film identity conflict")
				}
				visibleTitle := collapse(cache.text(node))
				attributeTitle := collapse(attr(node, "title"))
				if visibleTitle != "" && attributeTitle != "" && visibleTitle != attributeTitle {
					return "", 0, "", showingsParseFailure(ParseReasonFilmTitleConflicting, "film title conflicting")
				}
				candidate := visibleTitle
				if candidate == "" {
					candidate = attributeTitle
				}
				canonicalTitles = append(canonicalTitles, candidate)
				continue
			}
			dataFilm := attrAny(node, "data-film", "data-film-id")
			candidate := collapse(attr(node, "title"))
			if node.Parent == block && dataFilm != "" && candidate != "" {
				if dataFilm != filmID {
					return "", 0, "", showingsParseFailure(ParseReasonFilmIdentityConflict, "film identity conflict")
				}
				legacyTitles = append(legacyTitles, candidate)
			}
		}
		if node.Data == "img" && poster == "" {
			poster = strings.TrimSpace(attrAny(node, "data-src", "src"))
		}
	}
	var title string
	if len(canonicalTitles) > 0 {
		hasTitle := false
		for _, candidate := range canonicalTitles {
			if collapse(candidate) != "" {
				hasTitle = true
				break
			}
		}
		if !hasTitle {
			return "", 0, "", showingsParseFailure(ParseReasonFilmTitleMissing, "film title missing")
		}
		var ok bool
		title, ok = singleNonempty(canonicalTitles)
		if !ok {
			return "", 0, "", showingsParseFailure(ParseReasonFilmTitleConflicting, "film title conflicting")
		}
	} else {
		if len(legacyTitles) == 0 {
			return "", 0, "", showingsParseFailure(ParseReasonFilmTitleMissing, "film title missing")
		}
		if len(legacyTitles) != 1 {
			return "", 0, "", showingsParseFailure(ParseReasonFilmTitleConflicting, "film title conflicting")
		}
		title = legacyTitles[0]
	}
	match := runtimePattern.FindStringSubmatch(collapse(cache.text(block)))
	if len(match) == 0 {
		return "", 0, "", showingsParseFailure(ParseReasonFilmRuntimeMissing, "film runtime missing")
	}
	hours, err := strconv.ParseUint(match[1], 10, 64)
	if err != nil {
		return "", 0, "", showingsParseFailure(ParseReasonInvalidFilmRuntime, "invalid film runtime")
	}
	minutes := uint64(0)
	if match[2] != "" {
		minutes, err = strconv.ParseUint(match[2], 10, 64)
		if err != nil {
			return "", 0, "", showingsParseFailure(ParseReasonInvalidFilmRuntime, "invalid film runtime")
		}
	}
	if minutes >= 60 {
		return "", 0, "", showingsParseFailure(ParseReasonInvalidFilmRuntime, "invalid film runtime")
	}
	maxInt := uint64(^uint(0) >> 1)
	if hours > (maxInt-minutes)/60 {
		return "", 0, "", showingsParseFailure(ParseReasonInvalidFilmRuntime, "invalid film runtime")
	}
	runtime := int(hours*60 + minutes)
	if _, ok := schedule.RuntimeDuration(runtime); !ok {
		return "", 0, "", showingsParseFailure(ParseReasonInvalidFilmRuntime, "invalid film runtime")
	}
	return title, runtime, poster, nil
}

// blockSelection reads the tag on the poster of a film, « Sélection UGC
// Culte ». The block repeats it for small screens.
func blockSelection(block *html.Node, cache *showingsParseCache) []schedule.SessionLabel {
	var labels []schedule.SessionLabel
	for _, node := range cache.descendantElements(block) {
		if hasClass(node, "film-tag") && directlyOwnedByFilmBlock(node, block) {
			labels = append(labels, schedule.HouseSelection(schedule.ProviderUGC, cache.text(node))...)
		}
	}
	return schedule.NewSessionLabels(labels...)
}

// blockDirectors reads the directors of a film ("De Alan Mak, Andrew Lau"),
// optional evidence for TMDB matching.
func blockDirectors(block *html.Node, cache *showingsParseCache) []string {
	for _, node := range cache.descendantElements(block) {
		if node.Data != "p" || !directlyOwnedByFilmBlock(node, block) {
			continue
		}
		if names, ok := strings.CutPrefix(collapse(cache.text(node)), "De "); ok {
			return schedule.SplitDirectors(names)
		}
	}
	return nil
}

func showingCandidates(block *html.Node, cache *showingsParseCache) ([]*html.Node, bool) {
	seen := map[*html.Node]bool{}
	candidates := []*html.Node{}
	add := func(button *html.Node) {
		if !seen[button] {
			seen[button] = true
			candidates = append(candidates, button)
		}
	}
	malformedStructure := false
	for _, node := range cache.descendantElements(block) {
		if !directlyOwnedByFilmBlock(node, block) {
			continue
		}
		if node.Data == "button" && hasShowingAttribute(node) {
			add(node)
		}
		if !isShowingStructure(node) {
			continue
		}
		buttons := structuralShowingButtons(node, block, cache)
		directButtons := 0
		for _, button := range buttons {
			if directlyOwnedByFilmBlock(button, block) {
				add(button)
				directButtons++
			}
		}
		if directButtons == 0 {
			malformedStructure = true
		}
	}
	return candidates, malformedStructure
}

func classifyEmptyFilmBlocks(root *html.Node, cache *showingsParseCache) (map[*html.Node]string, map[*html.Node]bool, error) {
	filmIDs := map[*html.Node]string{}
	identitylessPackages := map[*html.Node]bool{}
	var err error
	walk(root, func(block *html.Node) {
		if err != nil || block.Type != html.ElementNode || attr(block, "id") != emptyFilmBlockID {
			return
		}
		buttons, _ := showingCandidates(block, cache)
		if len(buttons) == 0 {
			return
		}
		filmID := ""
		hasEmptyIdentity := false
		for _, button := range buttons {
			buttonFilm, hasIdentity, valid := strictProviderFilmID(button)
			if !valid || hasIdentity && hasEmptyIdentity || hasIdentity && filmID != "" && buttonFilm != filmID || !hasIdentity && filmID != "" {
				err = showingsParseFailure(ParseReasonShowingAttributesMissingOrConflicting, "showing required attribute missing or conflicting")
				return
			}
			if hasIdentity {
				filmID = buttonFilm
			} else {
				hasEmptyIdentity = true
			}
		}
		if hasEmptyIdentity {
			if hasDirectCanonicalFilmLink(block) {
				err = showingsParseFailure(ParseReasonShowingAttributesMissingOrConflicting, "showing required attribute missing or conflicting")
				return
			}
			identitylessPackages[block] = true
			return
		}
		filmIDs[block] = filmID
	})
	return filmIDs, identitylessPackages, err
}

func strictProviderFilmID(button *html.Node) (string, bool, bool) {
	filmID := ""
	for _, attribute := range button.Attr {
		switch strings.ToLower(attribute.Key) {
		case "data-filmid", "data-film-id", "data-film":
			value := strings.TrimSpace(attribute.Val)
			if value == "" {
				continue
			}
			if _, ok := positiveNumericID(value); !ok || filmID != "" && value != filmID {
				return "", true, false
			}
			filmID = value
		}
	}
	return filmID, filmID != "", true
}

func hasDirectCanonicalFilmLink(block *html.Node) bool {
	for _, node := range descendants(block, isCanonicalFilmHeading) {
		if directlyOwnedByFilmBlock(node, block) {
			return true
		}
	}
	return false
}

func directlyOwnedByFilmBlock(node, block *html.Node) bool {
	for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if isShowingBlockBoundary(ancestor) {
			return ancestor == block
		}
	}
	return false
}

func showingBlockFilmID(block *html.Node, derivedFilmIDs map[*html.Node]string) (string, bool) {
	if match := blockPattern.FindStringSubmatch(attr(block, "id")); len(match) == 2 {
		return match[1], true
	}
	filmID, ok := derivedFilmIDs[block]
	return filmID, ok
}

func validateShowingOwnership(root *html.Node, cache *showingsParseCache, derivedFilmIDs map[*html.Node]string, identitylessPackages map[*html.Node]bool) error {
	for _, candidate := range documentShowingCandidates(root, cache) {
		if directlyOwnedByAnyFilmBlock(candidate, identitylessPackages) {
			continue
		}
		owners := 0
		for ancestor := candidate.Parent; ancestor != nil; ancestor = ancestor.Parent {
			if _, ok := showingBlockFilmID(ancestor, derivedFilmIDs); ok {
				owners++
			}
		}
		if owners != 1 {
			return showingsParseFailure(ParseReasonUnrecognizedShowingOwnership, "unrecognized showing ownership")
		}
	}
	return nil
}

func directlyOwnedByAnyFilmBlock(node *html.Node, blocks map[*html.Node]bool) bool {
	for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if isShowingBlockBoundary(ancestor) {
			return blocks[ancestor]
		}
	}
	return false
}

func hasOnlyIdentitylessPackageBlocks(root *html.Node, identitylessPackages map[*html.Node]bool) bool {
	if len(identitylessPackages) == 0 {
		return false
	}
	onlyPackages := true
	walk(root, func(node *html.Node) {
		if !onlyPackages || node.Type != html.ElementNode {
			return
		}
		id := attr(node, "id")
		if id == emptyFilmBlockID {
			onlyPackages = identitylessPackages[node]
			return
		}
		if strings.HasPrefix(id, "bloc-showing-") {
			onlyPackages = false
		}
	})
	return onlyPackages
}

func documentShowingCandidates(root *html.Node, cache *showingsParseCache) []*html.Node {
	seen := map[*html.Node]bool{}
	candidates := []*html.Node{}
	add := func(node *html.Node) {
		if !seen[node] {
			seen[node] = true
			candidates = append(candidates, node)
		}
	}
	walk(root, func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}
		if node.Data == "button" && hasShowingAttribute(node) {
			add(node)
		}
		if !isShowingStructure(node) {
			return
		}
		add(node)
		if hasClass(node, "session") {
			for _, button := range cache.descendantButtons(node) {
				add(button)
			}
			return
		}
		if node.Parent != nil {
			for _, button := range cache.descendantButtons(node.Parent) {
				add(button)
			}
		}
	})
	return candidates
}

func isShowingStructure(node *html.Node) bool {
	return hasClass(node, "session") || hasClass(node, "screening-room") || hasClass(node, "screening-2D3D")
}

func structuralShowingButtons(node, block *html.Node, cache *showingsParseCache) []*html.Node {
	for container := node; container != nil; container = container.Parent {
		buttons := cache.descendantButtons(container)
		if container.Type == html.ElementNode && container.Data == "button" {
			buttons = append([]*html.Node{container}, buttons...)
		}
		if len(buttons) > 0 || container == block {
			return buttons
		}
	}
	return nil
}

func hasShowingAttribute(node *html.Node) bool {
	for _, attribute := range node.Attr {
		name := strings.ToLower(attribute.Key)
		switch name {
		case "data-filmid", "data-film-id", "data-cinemaid", "data-cinema-id", "data-version", "data-seancedate", "data-seance-date", "data-seancehour", "data-seance-hour":
			return true
		case "data-film", "data-cinema":
			if _, ok := positiveNumericID(strings.TrimSpace(attribute.Val)); ok {
				return true
			}
		}
		if strings.HasPrefix(name, "data-showing") {
			return true
		}
	}
	return false
}

func isCanonicalFilmHeading(node *html.Node) bool {
	return node.Type == html.ElementNode && node.Data == "a" && hasClass(node, "color--dark-blue") && node.Parent != nil && node.Parent.Type == html.ElementNode && node.Parent.Data == "div" && hasClass(node.Parent, "block--title") && hasClass(node.Parent, "text-uppercase")
}

func validateCanonicalFilmHref(raw, expectedFilmID, expectedCinemaID string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || strings.TrimSpace(raw) == "" || parsed.User != nil || parsed.Fragment != "" {
		return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
	}
	if parsed.Host != "" {
		if parsed.Scheme != "https" || strings.ToLower(parsed.Host) != "www.ugc.fr" {
			return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
		}
	} else if parsed.Scheme != "" {
		return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
	}
	values := parsed.Query()
	match := sluggedFilmPathPattern.FindStringSubmatch(path.Base(parsed.Path))
	if len(match) == 3 {
		if match[2] != expectedFilmID {
			return showingsParseFailure(ParseReasonFilmIdentityConflict, "film identity conflict")
		}
		return validateCanonicalFilmQueryID(values, "cinemaId", expectedCinemaID, true)
	}
	if parsed.Path != "film.html" && parsed.Path != "/film.html" {
		return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
	}
	if err := validateCanonicalFilmQueryID(values, "id", expectedFilmID, true); err != nil {
		return err
	}
	return validateCanonicalFilmQueryID(values, "cinemaId", expectedCinemaID, false)
}

func validateCanonicalFilmQueryID(values url.Values, key, expected string, required bool) error {
	identities := values[key]
	if len(identities) == 0 && !required {
		return nil
	}
	if len(identities) != 1 {
		return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
	}
	number, err := strconv.ParseUint(identities[0], 10, 64)
	if err != nil || number == 0 {
		return showingsParseFailure(ParseReasonInvalidFilmDetailLink, "invalid film detail link")
	}
	if identities[0] != expected {
		return showingsParseFailure(ParseReasonFilmIdentityConflict, "film identity conflict")
	}
	return nil
}

var nextSessionPattern = regexp.MustCompile(`(?i)^prochaine séance le(?: ([\p{L}\p{M}]+))? ([0-9]{1,2}) ([\p{L}\p{M}]+\.?) ([0-9]{4})$`)
var nextSessionPrefixPattern = regexp.MustCompile(`(?i)^prochaine séance(?:\s|$)`)

var frenchMonths = map[string]time.Month{
	"janvier":   time.January,
	"janv":      time.January,
	"janv.":     time.January,
	"février":   time.February,
	"févr":      time.February,
	"févr.":     time.February,
	"mars":      time.March,
	"avril":     time.April,
	"avr":       time.April,
	"avr.":      time.April,
	"mai":       time.May,
	"juin":      time.June,
	"juillet":   time.July,
	"juil":      time.July,
	"juil.":     time.July,
	"août":      time.August,
	"septembre": time.September,
	"sept":      time.September,
	"sept.":     time.September,
	"octobre":   time.October,
	"oct":       time.October,
	"oct.":      time.October,
	"novembre":  time.November,
	"nov":       time.November,
	"nov.":      time.November,
	"décembre":  time.December,
	"déc":       time.December,
	"déc.":      time.December,
}

var frenchWeekdays = map[string]time.Weekday{
	"dimanche": time.Sunday,
	"lundi":    time.Monday,
	"mardi":    time.Tuesday,
	"mercredi": time.Wednesday,
	"jeudi":    time.Thursday,
	"vendredi": time.Friday,
	"samedi":   time.Saturday,
}

func validateNextSessionOnly(root *html.Node, cinemaID string, serviceDate time.Time, location *time.Location, cache *showingsParseCache) (bool, error) {
	if len(documentShowingCandidates(root, cache)) != 0 {
		return false, nil
	}
	blocks := []*html.Node{}
	placeholders := []*html.Node{}
	malformedBlock := false
	walk(root, func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}
		id := attr(node, "id")
		if !strings.HasPrefix(id, "bloc-showing-film-") {
			return
		}
		if id == emptyFilmBlockID {
			placeholders = append(placeholders, node)
			return
		}
		match := blockPattern.FindStringSubmatch(id)
		if len(match) != 2 {
			malformedBlock = true
			return
		}
		if _, ok := positiveNumericID(match[1]); !ok {
			malformedBlock = true
			return
		}
		blocks = append(blocks, node)
	})
	if malformedBlock || len(blocks) == 0 {
		return false, nil
	}
	allBlocks := append(append([]*html.Node{}, blocks...), placeholders...)
	if !recognizedNextSessionRoot(root, allBlocks) {
		return false, nil
	}
	documentMarkerDates, err := nextSessionMarkerDates(root, location, cache)
	if err != nil {
		return false, nil
	}
	validMarkerCount := 0
	seenFilmIDs := map[string]bool{}
	for _, block := range blocks {
		filmID := blockPattern.FindStringSubmatch(attr(block, "id"))[1]
		if seenFilmIDs[filmID] {
			return false, nil
		}
		seenFilmIDs[filmID] = true
		headings := descendants(block, isCanonicalFilmHeading)
		if len(headings) != 1 || validateCanonicalFilmHref(attr(headings[0], "href"), filmID, cinemaID) != nil {
			return false, nil
		}
		for _, attribute := range []string{"data-film", "data-film-id", "data-filmid"} {
			if value := strings.TrimSpace(attr(headings[0], attribute)); value != "" && value != filmID {
				return false, nil
			}
		}
		markerDates, err := nextSessionMarkerDates(block, location, cache)
		if err != nil || len(markerDates) > 1 {
			return false, nil
		}
		if len(markerDates) == 1 {
			if !markerDates[0].After(serviceDate) {
				return false, nil
			}
			validMarkerCount++
		}
	}
	for _, placeholder := range placeholders {
		if placeholderCarriesIdentity(placeholder) || placeholderCarriesShowingEvidence(placeholder) || len(documentShowingCandidates(placeholder, cache)) != 0 {
			return false, nil
		}
		markerDates, err := nextSessionMarkerDates(placeholder, location, cache)
		if err != nil || len(markerDates) != 1 || !markerDates[0].After(serviceDate) {
			return false, nil
		}
		validMarkerCount++
	}
	if validMarkerCount == 0 || len(documentMarkerDates) != validMarkerCount {
		return false, nil
	}
	return true, nil
}

func recognizedNextSessionRoot(root *html.Node, blocks []*html.Node) bool {
	if len(blocks) == 0 || blocks[0].Parent == nil {
		return false
	}
	parent := blocks[0].Parent
	for _, block := range blocks[1:] {
		if block.Parent != parent {
			return false
		}
	}
	if parent.Type != html.ElementNode {
		return false
	}
	if parent.Data == "body" {
		return true
	}
	if attr(parent, "id") != "showings" {
		return false
	}
	showingsRoots := 0
	walk(root, func(node *html.Node) {
		if node.Type == html.ElementNode && attr(node, "id") == "showings" {
			showingsRoots++
		}
	})
	return showingsRoots == 1
}

func placeholderCarriesIdentity(block *html.Node) bool {
	found := false
	walk(block, func(node *html.Node) {
		if found || node.Type != html.ElementNode {
			return
		}
		href := strings.TrimSpace(attr(node, "href"))
		if isCanonicalFilmHeading(node) || node.Data == "a" && href != "" && !isInertControlHref(href) {
			found = true
			return
		}
		for _, attribute := range node.Attr {
			switch strings.ToLower(attribute.Key) {
			case "data-film", "data-filmid", "data-film-id", "data-cinema", "data-cinemaid", "data-cinema-id":
				if strings.TrimSpace(attribute.Val) != "" {
					found = true
					return
				}
			}
		}
	})
	return found
}

func isInertControlHref(value string) bool {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "javascript:void(0)") || strings.EqualFold(value, "javascript:void(0);")
}

func placeholderCarriesShowingEvidence(block *html.Node) bool {
	found := false
	walk(block, func(node *html.Node) {
		if found || node.Type != html.ElementNode {
			return
		}
		found = hasShowingAttribute(node) || isShowingStructure(node)
	})
	return found
}

func nextSessionMarkerDates(block *html.Node, location *time.Location, cache *showingsParseCache) ([]time.Time, error) {
	dates := []time.Time{}
	for _, node := range cache.descendantElements(block) {
		value := collapse(cache.text(node))
		if !nextSessionPrefixPattern.MatchString(value) {
			continue
		}
		hasMatchingDescendant := false
		for _, child := range cache.descendantElements(node) {
			if nextSessionPattern.MatchString(collapse(cache.text(child))) {
				hasMatchingDescendant = true
				break
			}
		}
		if hasMatchingDescendant {
			continue
		}
		date, err := parseNextSessionDate(value, location)
		if err != nil {
			return nil, err
		}
		dates = append(dates, date)
	}
	return dates, nil
}

func parseShowingButton(button *html.Node, cinemaID, filmID, serviceDate string, date time.Time, location *time.Location, title string, runtime int, poster string, cache *showingsParseCache) (schedule.ShowtimeRecord, error) {
	showingID := attrAny(button, "data-showing", "data-showing-id")
	buttonFilm, filmIDOK := providerNumericID(button, []string{"data-filmid", "data-film-id"}, "data-film")
	buttonCinema, cinemaIDOK := providerNumericID(button, []string{"data-cinemaid", "data-cinema-id"}, "data-cinema")
	version := strings.ToUpper(collapse(attr(button, "data-version")))
	rawDate := attrAny(button, "data-seancedate", "data-seance-date")
	rawHour := attrAny(button, "data-seancehour", "data-seance-hour")
	if showingID == "" || !filmIDOK || buttonFilm != filmID || !cinemaIDOK || buttonCinema != cinemaID || version == "" || rawDate == "" || rawHour == "" {
		return schedule.ShowtimeRecord{}, showingsParseFailure(ParseReasonShowingAttributesMissingOrConflicting, "showing required attribute missing or conflicting")
	}
	language, err := normalizeLanguage(version)
	if err != nil {
		return schedule.ShowtimeRecord{}, newShowingsParseError(ParseReasonUnknownShowingVersion, err)
	}
	clock, err := time.Parse("15:04", rawHour)
	if err != nil {
		return schedule.ShowtimeRecord{}, showingsParseFailure(ParseReasonInvalidShowingHour, "invalid showing hour")
	}
	hour, minute := clock.Hour(), clock.Minute()
	if hour > 2 && hour < 8 || hour == 2 && minute > 0 {
		return schedule.ShowtimeRecord{}, showingsParseFailure(ParseReasonShowingOutsideCinemaDay, "showing outside cinema day")
	}
	startDate := date
	if hour < 8 {
		startDate = date.AddDate(0, 0, 1)
	}
	start := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), hour, minute, 0, 0, location)
	parsedAttrDate, err := parseProviderDate(rawDate, location)
	if err != nil || (!sameDay(parsedAttrDate, date) && !sameDay(parsedAttrDate, startDate)) {
		return schedule.ShowtimeRecord{}, showingsParseFailure(ParseReasonInvalidShowingDate, "invalid showing date")
	}
	format := showingFormat(button, cache)
	if !validShowingFormat(format) {
		return schedule.ShowtimeRecord{}, showingsParseFailure(ParseReasonUnknownShowingFormat, "unknown showing format")
	}
	room := ""
	for ancestor := button.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if node := cache.firstDescendantWithClass(ancestor, "screening-room"); node != nil {
			room = collapse(cache.text(node))
		}
		if room != "" || isShowingFilmBlock(ancestor) {
			break
		}
	}
	end, err := parseShowingEndTime(button, start, cache)
	if err != nil {
		return schedule.ShowtimeRecord{}, err
	}
	return schedule.ShowtimeRecord{ID: "ugc-showing-" + showingID, ProviderShowingID: showingID, ServiceDate: serviceDate, TheaterID: "ugc-" + cinemaID, Movie: schedule.MovieRecord{ProviderID: filmID, Slug: "ugc-film-" + filmID, Title: title, RuntimeMinutes: runtime, PosterURL: poster}, StartTime: start, EndTime: end, Language: language, ProviderVersion: version, Format: format, Room: room, BookingURL: "https://www.ugc.fr/reservationSeances.html?id=" + url.QueryEscape(showingID)}, nil
}

func parseShowingEndTime(button *html.Node, start time.Time, cache *showingsParseCache) (time.Time, error) {
	var nodes []*html.Node
	for _, node := range cache.descendantElements(button) {
		if !hasClass(node, "screening-time-end") {
			continue
		}
		owner := node.Parent
		for owner != nil && (owner.Type != html.ElementNode || owner.Data != "button") {
			owner = owner.Parent
		}
		if owner == button {
			nodes = append(nodes, node)
		}
	}
	if len(nodes) != 1 {
		return time.Time{}, showingsParseFailure(ParseReasonShowingEndMissingOrConflicting, "showing end missing or conflicting")
	}
	match := showingEndPattern.FindStringSubmatch(collapse(cache.text(nodes[0])))
	if match == nil {
		return time.Time{}, showingsParseFailure(ParseReasonInvalidShowingEnd, "invalid showing end")
	}
	clock, err := time.Parse("15:04", match[1])
	if err != nil {
		return time.Time{}, showingsParseFailure(ParseReasonInvalidShowingEnd, "invalid showing end")
	}
	localStart := start.In(start.Location())
	date := time.Date(localStart.Year(), localStart.Month(), localStart.Day(), 0, 0, 0, 0, start.Location())
	end := time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, start.Location())
	if end.Before(localStart) {
		next := date.AddDate(0, 0, 1)
		end = time.Date(next.Year(), next.Month(), next.Day(), clock.Hour(), clock.Minute(), 0, 0, start.Location())
	}
	if !end.After(localStart) {
		return time.Time{}, showingsParseFailure(ParseReasonInvalidShowingEnd, "invalid showing end")
	}
	return end, nil
}

func isShowingFilmBlock(node *html.Node) bool {
	id := attr(node, "id")
	return id == emptyFilmBlockID || blockPattern.MatchString(id)
}

func isShowingBlockBoundary(node *html.Node) bool {
	id := attr(node, "id")
	return strings.HasPrefix(id, emptyFilmBlockID) || strings.HasPrefix(id, "bloc-showing-movie-")
}

func validShowingFormat(v schedule.Format) bool {
	switch v {
	case "2D", "3D", "IMAX", "DOLBY", "4DX", schedule.FormatInfinityVision:
		return true
	}
	return false
}
func parseProviderDate(value string, location *time.Location) (time.Time, error) {
	for _, layout := range []string{"02/01/2006", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date")
}
func sameDay(a, b time.Time) bool { return a.Year() == b.Year() && a.YearDay() == b.YearDay() }
