package geocoding

import (
	"context"
	"errors"
	"testing"
	"time"
)

func published(id, address string, status Status, latitude, longitude, score float64) TheaterPosition {
	location := &Location{Status: status, Latitude: &latitude, Longitude: &longitude, AddressHash: AddressHash(address, "87000", "Limoges"), UpdatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	if status == StatusMatched {
		location.MatchScore, location.MatchedLabel = &score, address+" 87000 Limoges"
	}
	return TheaterPosition{TheaterID: id, Name: "Cinéma " + id, Address: address, PostalCode: "87000", City: "Limoges", Location: location}
}

func TestDescribePositionsNamesWhatNeedsAttention(t *testing.T) {
	latitude, longitude, score := 45.8, 1.2, .8
	hash := AddressHash("1 rue Neuve", "87000", "Limoges")
	verified := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	location := func(status Status, hash, label string, score float64) *Location {
		result := &Location{Status: status, AddressHash: hash, MatchedLabel: label, MatchScore: &score}
		if status == StatusMatched || status == StatusManual {
			result.Latitude, result.Longitude = &latitude, &longitude
		}
		return result
	}
	confirmed := location(StatusMatched, hash, "1 Avenue Autre 87000 Limoges", .5)
	confirmed.VerifiedAt = &verified
	for _, test := range []struct {
		name      string
		location  *Location
		published bool
		issue     Issue
		check     CheckReason
	}{
		{name: "never searched", issue: IssueNew},
		{name: "ambiguous", location: location(StatusAmbiguous, hash, "Rue Neuve", score), issue: IssueAmbiguous},
		{name: "not found", location: location(StatusNotFound, hash, "", score), issue: IssueNotFound},
		{name: "matched elsewhere", location: location(StatusMatched, AddressHash("old", "87000", "Limoges"), "x", score), issue: IssueAddressChanged},
		{name: "matched", location: location(StatusMatched, hash, "1 Rue Neuve 87000 Limoges", .9), published: true},
		{name: "low score", location: location(StatusMatched, hash, "1 Rue Neuve 87000 Limoges", .74), published: true, check: CheckLowScore},
		{name: "other street", location: location(StatusMatched, hash, "1 Avenue Autre 87000 Limoges", .9), published: true, check: CheckOtherStreet},
		{name: "confirmed", location: confirmed, published: true},
		{name: "manual without address", location: location(StatusManual, "", "", score), published: true},
		{name: "manual", location: location(StatusManual, hash, "", score), published: true},
		{name: "manual moved", location: location(StatusManual, AddressHash("old", "87000", "Limoges"), "", score), published: true, check: CheckAddressChanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			items := []TheaterPosition{{TheaterID: "ugc-1", Address: "1 rue Neuve", PostalCode: "87000", City: "Limoges", Location: test.location}}
			describePositions(items)
			var check CheckReason
			if items[0].Check != nil {
				check = items[0].Check.Reason
			}
			if items[0].Published != test.published || items[0].Issue != test.issue || check != test.check {
				t.Fatalf("published=%t issue=%q check=%q", items[0].Published, items[0].Issue, check)
			}
		})
	}
}

func TestDescribePositionsFlagsTheLeastSupportedOfTwoCloseCinemas(t *testing.T) {
	build := func() []TheaterPosition {
		return []TheaterPosition{
			published("ester", "260 avenue Aristide Briand", StatusManual, 45.83050, 1.26, 0),
			published("lido", "3 avenue du Général-de-Gaulle", StatusMatched, 45.83062, 1.26, .97),
			published("far", "12 rue Haute", StatusMatched, 45.84, 1.26, .97),
		}
	}
	items := build()
	describePositions(items)
	check := items[0].Check
	if check == nil || check.Reason != CheckNearTheater || check.NearTheaterID != "lido" || check.NearName != "Cinéma lido" || check.DistanceMeters != 13 || items[1].Check != nil || items[2].Check != nil {
		t.Fatalf("checks=%+v %+v %+v", check, items[1].Check, items[2].Check)
	}

	confirmed := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	items = build()
	items[0].Location.VerifiedAt = &confirmed
	describePositions(items)
	if items[0].Check != nil || items[1].Check != nil {
		t.Fatal("a confirmed pair is still flagged")
	}
	// The neighbour moved after the confirmation: the question is open again.
	items = build()
	items[0].Location.VerifiedAt = &confirmed
	items[1].Location.UpdatedAt = confirmed.Add(time.Hour)
	describePositions(items)
	if items[0].Check != nil || items[1].Check == nil {
		t.Fatal("a neighbour placed later is not flagged")
	}

	items = build()
	items[1].Address = "260 av. Aristide-Briand"
	items[1].Location.AddressHash = AddressHash(items[1].Address, "87000", "Limoges")
	items[1].Location.MatchedLabel = "260 Avenue Aristide Briand 87000 Limoges"
	describePositions(items)
	if items[0].Check != nil || items[1].Check != nil {
		t.Fatal("two cinemas at one address are flagged")
	}
}

func TestDifferentStreetAndCityComparisons(t *testing.T) {
	for _, test := range []struct {
		address, label string
		want           bool
	}{
		{"rue de la Belle Allée", "Rue de Bellevue 16100 Châteaubernard", true},
		{"40 rue de Béthune", "40 Rue de Bethune 59000 Lille", false},
		{"3 av. du Gal de Gaulle", "3 Avenue du Général de Gaulle 87000 Limoges", false},
		{"Place Clémenceau", "Place Georges Clemenceau 64000 Pau", false},
		{"Rue des Frères Lumiere", "Rue Lumières 69008 Lyon", false},
		{"Rue de la Gare", "59000 Lille", false},
	} {
		if got := differentStreet(test.address, test.label); got != test.want {
			t.Errorf("differentStreet(%q,%q)=%t", test.address, test.label, got)
		}
	}
	if !sameCity("Paris 5e arrondissement", "Paris") || !sameCity("Villeneuve-d'Ascq", "VILLENEUVE D'ASCQ") || sameCity("Limoges", "Couzeix") {
		t.Fatal("city comparison")
	}
}

type queryProvider struct {
	queries []Query
	answer  func(Query) ([]Candidate, error)
}

func (p *queryProvider) Search(_ context.Context, query Query) ([]Candidate, error) {
	p.queries = append(p.queries, query)
	return p.answer(query)
}

func TestCandidatesSearchTheAddressThenWithoutItsPostalCode(t *testing.T) {
	found := []Candidate{
		{Label: "Rue Neuve 87270 Couzeix", Score: .6, HasScore: true, Latitude: 45.9, Longitude: 1.2, HasCoordinates: true, City: "Couzeix", PostalCode: "87270", Type: "street"},
		{Label: "1 Rue Neuve 87000 Limoges", Score: .9, HasScore: true, Latitude: 45.8, Longitude: 1.2, HasCoordinates: true, City: "Limoges", PostalCode: "87000", Type: "housenumber"},
		{Label: "Sans point", Score: .95, HasScore: true},
	}
	provider := &queryProvider{answer: func(query Query) ([]Candidate, error) {
		if query.PostalCode != "" {
			return nil, ErrQueryRejected
		}
		return found, nil
	}}
	store := &resolutionMemoryStore{theater: Theater{Address: "1 rue Neuve", PostalCode: "87999", City: "Limoges"}}
	service := NewResolutionService(store, provider, nil)
	candidates, err := service.Candidates(t.Context(), "ugc", "25", "")
	if err != nil || len(candidates) != 2 || !candidates[0].SameCity || candidates[1].SameCity || candidates[0].Type != "housenumber" {
		t.Fatalf("candidates=%+v err=%v", candidates, err)
	}
	if len(provider.queries) != 2 || provider.queries[1].Text != "1 rue Neuve Limoges" || provider.queries[0].Limit != 5 {
		t.Fatalf("queries=%+v", provider.queries)
	}
	provider.queries = nil
	if _, err := service.Candidates(t.Context(), "ugc", "25", "  12   rue Haute "); err != nil || len(provider.queries) != 1 || provider.queries[0].Text != "12 rue Haute" {
		t.Fatalf("text queries=%+v err=%v", provider.queries, err)
	}
	for _, text := range []string{"ab", "(rue Haute)"} {
		if _, err := service.Candidates(t.Context(), "ugc", "25", text); !errors.Is(err, ErrResolutionInvalid) {
			t.Fatalf("text %q err=%v", text, err)
		}
	}
	provider.answer = func(Query) ([]Candidate, error) { return nil, errors.New("secret body") }
	if _, err := service.Candidates(t.Context(), "ugc", "25", ""); !errors.Is(err, ErrCandidateSearch) {
		t.Fatalf("failure err=%v", err)
	}
	store.err = ErrResolutionNotFound
	if _, err := service.Candidates(t.Context(), "ugc", "99", ""); !errors.Is(err, ErrResolutionNotFound) {
		t.Fatalf("unknown cinema err=%v", err)
	}
}
