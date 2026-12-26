package geocoding

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Issue tells why a cinema has no public position.
type Issue string

const (
	IssueNew            Issue = "new"
	IssueAddressChanged Issue = "address_changed"
	IssueAmbiguous      Issue = "ambiguous"
	IssueNotFound       Issue = "not_found"
)

// CheckReason tells why a public position deserves a second look.
type CheckReason string

const (
	CheckAddressChanged CheckReason = "address_changed"
	CheckNearTheater    CheckReason = "near_theater"
	CheckOtherStreet    CheckReason = "other_street"
	CheckLowScore       CheckReason = "low_score"
)

const (
	// Two cinemas closer than this with different addresses are suspicious.
	nearTheaterMeters = 30
	// IGN matches under this score are worth a look; 0.70 is accepted.
	lowScoreLimit = 0.75
)

type PositionCheck struct {
	Reason CheckReason
	// Set for near_theater only.
	DistanceMeters int
	NearTheaterID  string
	NearName       string
}

// TheaterPosition is one current cinema with everything known of its position.
type TheaterPosition struct {
	Provider          string
	ProviderTheaterID string
	TheaterID         string
	Slug              string
	Name              string
	Address           string
	PostalCode        string
	City              string
	UpcomingShowtimes int
	// Nil when the cinema was never geocoded nor placed.
	Location *Location

	Published           bool
	Issue               Issue
	Check               *PositionCheck
	CanAcceptSuggestion bool
	SuggestionSameCity  bool
}

// describePositions fills the derived fields of every cinema.
func describePositions(items []TheaterPosition) {
	for index := range items {
		describePosition(&items[index])
	}
	flagNearTheaters(items)
}

func describePosition(item *TheaterPosition) {
	location := item.Location
	if location == nil {
		item.Issue = IssueNew
		return
	}
	changed := location.AddressHash != AddressHash(item.Address, item.PostalCode, item.City)
	switch {
	case location.Status == StatusManual:
		item.Published = true
		// Positions saved before the hash was kept have none: nothing to compare.
		if changed && location.AddressHash != "" {
			item.Check = &PositionCheck{Reason: CheckAddressChanged}
		}
	case changed:
		item.Issue = IssueAddressChanged
	case location.Status == StatusAmbiguous:
		item.Issue = IssueAmbiguous
		if suggestion := location.Suggestion; suggestion != nil {
			item.SuggestionSameCity = sameCity(item.City, suggestion.City)
			item.CanAcceptSuggestion = suggestion.Latitude != nil && suggestion.Longitude != nil && validCoordinates(*suggestion.Latitude, *suggestion.Longitude)
		}
	case location.Status == StatusNotFound:
		item.Issue = IssueNotFound
	default:
		item.Published = true
		if location.VerifiedAt != nil {
			return
		}
		if differentStreet(item.Address, location.MatchedLabel) {
			item.Check = &PositionCheck{Reason: CheckOtherStreet}
		} else if location.MatchScore != nil && *location.MatchScore < lowScoreLimit {
			item.Check = &PositionCheck{Reason: CheckLowScore}
		}
	}
}

// flagNearTheaters flags one cinema of each suspicious pair: the one whose
// position is the least supported. A pair is settled once a person confirmed
// one of its positions while the other was already in place.
func flagNearTheaters(items []TheaterPosition) {
	const latitudeWindow = nearTheaterMeters / 111_000.0
	published := make([]int, 0, len(items))
	for index := range items {
		if items[index].Published {
			published = append(published, index)
		}
	}
	slices.SortFunc(published, func(left, right int) int {
		return cmp.Or(cmp.Compare(*items[left].Location.Latitude, *items[right].Location.Latitude), cmp.Compare(items[left].TheaterID, items[right].TheaterID))
	})
	for position, left := range published {
		for _, right := range published[position+1:] {
			first, second := &items[left], &items[right]
			if *second.Location.Latitude-*first.Location.Latitude > latitudeWindow {
				break
			}
			distance := distanceMeters(first.Location, second.Location)
			if distance >= nearTheaterMeters || sameAddress(first, second) || confirmedAfter(first.Location, second.Location) || confirmedAfter(second.Location, first.Location) {
				continue
			}
			suspect, neighbor := first, second
			if positionSupport(second.Location) < positionSupport(first.Location) {
				suspect, neighbor = second, first
			}
			if suspect.Check != nil && (suspect.Check.Reason == CheckAddressChanged || suspect.Check.Reason == CheckNearTheater) {
				continue
			}
			suspect.Check = &PositionCheck{Reason: CheckNearTheater, DistanceMeters: int(math.Round(distance)), NearTheaterID: neighbor.TheaterID, NearName: neighbor.Name}
		}
	}
}

func confirmedAfter(confirmed, other *Location) bool {
	return confirmed.VerifiedAt != nil && !confirmed.VerifiedAt.Before(other.UpdatedAt)
}

// positionSupport orders positions by how much is known about them.
func positionSupport(location *Location) float64 {
	switch {
	case location.VerifiedAt != nil:
		return 2
	case location.Status == StatusMatched && location.MatchScore != nil:
		return *location.MatchScore
	default:
		return -1
	}
}

func distanceMeters(first, second *Location) float64 {
	const earthRadius = 6_371_000
	radians := math.Pi / 180
	latitude := (*second.Latitude - *first.Latitude) * radians
	longitude := (*second.Longitude - *first.Longitude) * radians
	value := math.Pow(math.Sin(latitude/2), 2) + math.Cos(*first.Latitude*radians)*math.Cos(*second.Latitude*radians)*math.Pow(math.Sin(longitude/2), 2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(value)))
}

var (
	labelTown      = regexp.MustCompile(`(?:^|\s)\d{5}\s.*$`)
	arrondissement = regexp.MustCompile(`(?i)\s+\d{1,2}(?:er|e|eme|ème)\s+arrondissement$`)
	houseNumber    = regexp.MustCompile(`\d+`)
)

// Words that say what kind of street it is, or link the words of its name.
var streetFillers = func() map[string]bool {
	words := strings.Fields(`rue avenue av ave boulevard bd bld blvd boul place pl allee allees all chemin ch che route rte quai cours crs
		impasse imp square sq esplanade promenade passage parvis rond point zone zac za zi centre commercial cc bis ter
		de du des da la le les au aux en et sur sous saint st sainte ste
		general gal docteur dr president pdt marechal mal professeur pr colonel col commandant cdt capitaine cne`)
	result := make(map[string]bool, len(words))
	for _, word := range words {
		result[word] = true
	}
	return result
}()

// streetWords returns the words that name the street, without accents.
func streetWords(address string) []string {
	folded := strings.ReplaceAll(norm.NFKD.String(fold.String(address)), "œ", "oe")
	var plain strings.Builder
	for _, character := range folded {
		if !unicode.Is(unicode.Mn, character) {
			plain.WriteRune(character)
		}
	}
	words := strings.FieldsFunc(plain.String(), func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsNumber(character)
	})
	return slices.DeleteFunc(words, func(word string) bool {
		return len(word) < 2 || streetFillers[word] || strings.IndexFunc(word, unicode.IsLetter) < 0
	})
}

func shareStreetWord(left, right []string) bool {
	return slices.ContainsFunc(left, func(word string) bool {
		return slices.ContainsFunc(right, func(other string) bool { return similarWords(word, other) })
	})
}

// similarWords accepts one different letter in words of four letters or more.
func similarWords(left, right string) bool {
	if left == right {
		return true
	}
	first, second := []rune(left), []rune(right)
	if len(first) > len(second) {
		first, second = second, first
	}
	if len(first) < 4 || len(second)-len(first) > 1 {
		return false
	}
	start := 0
	for start < len(first) && first[start] == second[start] {
		start++
	}
	if len(first) == len(second) {
		return slices.Equal(first[start+1:], second[start+1:])
	}
	return slices.Equal(first[start:], second[start+1:])
}

// differentStreet reports that the IGN label names no word of the address.
func differentStreet(address, label string) bool {
	matched := streetWords(labelTown.ReplaceAllString(label, ""))
	return len(matched) > 0 && !shareStreetWord(matched, streetWords(address))
}

func sameAddress(first, second *TheaterPosition) bool {
	if AddressHash(first.Address, first.PostalCode, first.City) == AddressHash(second.Address, second.PostalCode, second.City) {
		return true
	}
	firstNumber, secondNumber := houseNumber.FindString(first.Address), houseNumber.FindString(second.Address)
	return (firstNumber == secondNumber || firstNumber == "" || secondNumber == "") && shareStreetWord(streetWords(first.Address), streetWords(second.Address))
}

// sameCity compares town names; IGN never names the arrondissement.
func sameCity(theaterCity, candidateCity string) bool {
	return cityKey(arrondissement.ReplaceAllString(theaterCity, "")) == cityKey(candidateCity)
}

// upcomingSince is the first service date that can hold a session after now.
func upcomingSince(now time.Time) string {
	return now.UTC().AddDate(0, 0, -1).Format(time.DateOnly)
}
