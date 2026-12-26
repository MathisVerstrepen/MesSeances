package geocoding

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memoryStore struct {
	theaters  []Theater
	saved     []Location
	selectErr error
	saveErr   error
	kept      []Location
}

func (s *memoryStore) KeepManualAddresses(_ context.Context, locations []Location) error {
	s.kept = append(s.kept, locations...)
	return nil
}

func (s *memoryStore) Select(context.Context) ([]Theater, error) {
	return s.theaters, s.selectErr
}
func (s *memoryStore) Save(_ context.Context, _ *Location, location Location) (bool, error) {
	if s.saveErr != nil {
		return false, s.saveErr
	}
	s.saved = append(s.saved, location)
	return true, nil
}

type fakeProvider struct {
	candidates []Candidate
	err        error
	calls      int
}

func (p *fakeProvider) Search(context.Context, Query) ([]Candidate, error) {
	p.calls++
	return p.candidates, p.err
}

func TestRunnerMatchesSkipsAndWritesAddressChanges(t *testing.T) {
	now := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	base := Theater{Provider: "ugc", ProviderID: "25", Address: "40 rue de Béthune", PostalCode: "59000", City: "Lille"}
	manual := base
	manual.ProviderID = "26"
	manual.Location = &Location{Status: StatusManual}
	unchanged := base
	unchanged.ProviderID = "27"
	unchanged.Location = &Location{Status: StatusMatched, AddressHash: AddressHash(unchanged.Address, unchanged.PostalCode, unchanged.City)}
	stale := base
	stale.ProviderID = "28"
	stale.Location = &Location{Status: StatusNotFound, AddressHash: AddressHash("old", stale.PostalCode, stale.City)}
	store := &memoryStore{theaters: []Theater{manual, unchanged, base, stale}}
	provider := &fakeProvider{candidates: []Candidate{{Longitude: 3.0612, Latitude: 50.6321, HasCoordinates: true, Label: "40 Rue de Béthune 59000 Lille", Score: .91, HasScore: true, PostalCode: "59000", City: "LILLE", Type: "housenumber"}}}
	runner, err := NewRunner(store, provider, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	summary, err := runner.Run(context.Background(), RunOptions{})
	if err != nil || summary.Selected != 2 || summary.Skipped != 2 || summary.Matched != 2 || summary.Written != 2 || len(store.saved) != 2 || provider.calls != 2 || len(store.kept) != 1 || store.kept[0].ProviderTheaterID != "26" || store.kept[0].AddressHash != unchanged.Location.AddressHash {
		t.Fatalf("summary=%+v saved=%d calls=%d err=%v", summary, len(store.saved), provider.calls, err)
	}
}

func TestRunnerNormalizesStoredAndCandidatePostalCodes(t *testing.T) {
	for _, test := range []struct {
		name, stored, candidate, candidateType string
		want                                   Status
	}{
		{name: "normal", stored: "29600", candidate: "29600", candidateType: "housenumber", want: StatusMatched},
		{name: "stored internal space", stored: "29 600", candidate: "29600", candidateType: "housenumber", want: StatusMatched},
		{name: "candidate internal space", stored: "29600", candidate: "29 600", candidateType: "housenumber", want: StatusMatched},
		{name: "ASCII whitespace", stored: " \t29\n600\r ", candidate: "29\t600", candidateType: "housenumber", want: StatusMatched},
		{name: "nonbreaking spaces", stored: "29\u00a0600", candidate: "29\u202f600", candidateType: "housenumber", want: StatusMatched},
		{name: "leading zero", stored: "01 000", candidate: "01000", candidateType: "housenumber", want: StatusMatched},
		{name: "postcode mismatch", stored: "29 600", candidate: "29 610", candidateType: "housenumber", want: StatusAmbiguous},
		{name: "punctuation is not whitespace", stored: "29-600", candidate: "29600", candidateType: "housenumber", want: StatusAmbiguous},
		{name: "Cineville street remains ambiguous", stored: "29 600", candidate: "29600", candidateType: "street", want: StatusAmbiguous},
	} {
		t.Run(test.name, func(t *testing.T) {
			theater := Theater{Provider: "cineville", ProviderID: "4672", Address: "ZAC Saint-Fiacre Rue Karine Ruby", PostalCode: test.stored, City: "Plourin-Lès-Morlaix"}
			store := &memoryStore{theaters: []Theater{theater}}
			provider := &fakeProvider{candidates: []Candidate{{Longitude: -3.83, Latitude: 48.57, HasCoordinates: true, Label: "Rue Saint Fiacre 29600 Plourin-lès-Morlaix", Score: .8, HasScore: true, PostalCode: test.candidate, City: theater.City, Type: test.candidateType}}}
			runner, err := NewRunner(store, provider, nil)
			if err != nil {
				t.Fatal(err)
			}
			summary, err := runner.Run(t.Context(), RunOptions{})
			if err != nil || summary.Selected != 1 || summary.Failed != 0 || summary.Written != 1 || len(store.saved) != 1 || provider.calls != 1 {
				t.Fatalf("summary=%+v saved=%+v calls=%d err=%v", summary, store.saved, provider.calls, err)
			}
			location := store.saved[0]
			if location.Status != test.want || location.AddressHash != AddressHash(theater.Address, test.stored, theater.City) || store.theaters[0].PostalCode != test.stored {
				t.Fatalf("location=%+v stored postcode=%q", location, store.theaters[0].PostalCode)
			}
			if test.want == StatusAmbiguous && location.Suggestion == nil {
				t.Fatal("ambiguous location has no reviewable suggestion")
			}
		})
	}
}

func TestRunnerSelectionMatrix(t *testing.T) {
	address, postalCode, city := "40 rue de Béthune", "59000", "Lille"
	currentHash := AddressHash(address, postalCode, city)
	oldHash := AddressHash("old address", postalCode, city)
	tests := []struct {
		name     string
		location *Location
		want     bool
	}{
		{name: "new row", want: true},
		{name: "unchanged matched", location: &Location{Status: StatusMatched, AddressHash: currentHash}, want: false},
		{name: "changed matched", location: &Location{Status: StatusMatched, AddressHash: oldHash}, want: true},
		{name: "unchanged manual", location: &Location{Status: StatusManual}, want: false},
		{name: "changed manual", location: &Location{Status: StatusManual, AddressHash: oldHash}, want: false},
		{name: "unchanged ambiguous", location: &Location{Status: StatusAmbiguous, AddressHash: currentHash}, want: true},
		{name: "changed ambiguous", location: &Location{Status: StatusAmbiguous, AddressHash: oldHash}, want: true},
		{name: "unchanged not found", location: &Location{Status: StatusNotFound, AddressHash: currentHash}, want: false},
		{name: "changed not found", location: &Location{Status: StatusNotFound, AddressHash: oldHash}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := processable(test.location, currentHash, true); got != test.want {
				t.Fatalf("processable=%t want=%t", got, test.want)
			}
		})
	}
	if processable(&Location{Status: StatusAmbiguous, AddressHash: currentHash}, currentHash, false) {
		t.Fatal("an automatic run searches again an unchanged ambiguous row")
	}
}

func TestRunnerNeededStopsOnceEveryAddressWasSearched(t *testing.T) {
	theater := Theater{Provider: "ugc", ProviderID: "25", Address: "(Centre commercial)", PostalCode: "59000", City: "Lille"}
	store := &memoryStore{theaters: []Theater{theater}}
	runner, _ := NewRunner(store, &fakeProvider{err: ErrQueryRejected}, nil)
	if needed, err := runner.Needed(t.Context(), RunOptions{}); err != nil || !needed {
		t.Fatalf("new cinema needed=%t err=%v", needed, err)
	}
	summary, err := runner.Run(t.Context(), RunOptions{})
	if err != nil || summary.NotFound != 1 || summary.Failed != 0 || len(store.saved) != 1 {
		t.Fatalf("rejected address summary=%+v saved=%+v err=%v", summary, store.saved, err)
	}
	store.theaters[0].Location = &store.saved[0]
	if needed, err := runner.Needed(t.Context(), RunOptions{}); err != nil || needed {
		t.Fatalf("same address needed=%t err=%v", needed, err)
	}
	store.theaters[0].Address = "12 rue Neuve"
	if needed, _ := runner.Needed(t.Context(), RunOptions{}); !needed {
		t.Fatal("changed address is not searched again")
	}
	store.selectErr = errors.New("database secret")
	if _, err := runner.Needed(t.Context(), RunOptions{}); err == nil {
		t.Fatal("selection failure was hidden")
	}
}

func TestRunnerAmbiguousNotFoundAndPartialFailure(t *testing.T) {
	theaters := []Theater{{Provider: "ugc", ProviderID: "1", Address: "", PostalCode: "59000", City: "Lille"}, {Provider: "ugc", ProviderID: "2", Address: "2 rue", PostalCode: "59000", City: "Lille"}}
	store := &memoryStore{theaters: theaters}
	provider := &fakeProvider{candidates: []Candidate{{Label: "2 Rue", Score: .95, HasScore: true, PostalCode: "59100", City: "Lille", Type: "housenumber"}}}
	runner, _ := NewRunner(store, provider, func() time.Time { return time.Now().UTC() })
	summary, err := runner.Run(context.Background(), RunOptions{})
	if err != nil || summary.NotFound != 1 || summary.Ambiguous != 1 || summary.Written != 2 || provider.calls != 1 {
		t.Fatalf("summary=%+v calls=%d err=%v", summary, provider.calls, err)
	}
	provider.err = errors.New("secret provider failure")
	store.saved = nil
	summary, err = runner.Run(context.Background(), RunOptions{})
	if err == nil || summary.Selected != 2 || summary.NotFound != 1 || summary.Failed != 1 || summary.Written != 1 || len(store.saved) != 1 {
		t.Fatalf("failure summary=%+v saved=%d err=%v", summary, len(store.saved), err)
	}
}

func TestEvaluateUsesHighestAcceptedCandidateAndStableTie(t *testing.T) {
	theater := Theater{Provider: "ugc", ProviderID: "25", PostalCode: "59000", City: "Béthune"}
	candidates := []Candidate{
		{Longitude: 2, Latitude: 50, HasCoordinates: true, Label: "first", Score: .8, HasScore: true, PostalCode: "59000", City: "Bethune", Type: "housenumber"},
		{Longitude: 3, Latitude: 51, HasCoordinates: true, Label: "second", Score: .8, HasScore: true, PostalCode: "59000", City: "Béthune", Type: "housenumber"},
	}
	location, err := evaluate(theater, "hash", candidates, time.Now())
	if err != nil || location.Status != StatusMatched || location.MatchedLabel != "first" || *location.Longitude != 2 {
		t.Fatalf("location=%+v err=%v", location, err)
	}
}

func TestEvaluateStreetAcceptanceBoundaries(t *testing.T) {
	valid := Candidate{Longitude: 2, Latitude: 50, HasCoordinates: true, Label: "Rue du cinéma", Score: .70, HasScore: true, PostalCode: "59000", City: "Lille", Type: "street"}
	tests := []struct {
		name      string
		theater   Theater
		candidate Candidate
		want      Status
	}{
		{name: "CGR numberless", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusMatched},
		{name: "Pathe numberless", theater: Theater{Provider: "pathe", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusMatched},
		{name: "Kinepolis numberless", theater: Theater{Provider: "kinepolis", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusMatched},
		{name: "UGC excluded", theater: Theater{Provider: "ugc", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusAmbiguous},
		{name: "ASCII number excluded", theater: Theater{Provider: "cgr", Address: "2 Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusAmbiguous},
		{name: "Unicode number excluded", theater: Theater{Provider: "pathe", Address: "Rue du cinéma ２", PostalCode: "59000", City: "Lille"}, candidate: valid, want: StatusAmbiguous},
		{name: "below score", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.Score = .699999 }), want: StatusAmbiguous},
		{name: "invalid coordinates", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.Latitude = 91 }), want: StatusAmbiguous},
		{name: "postcode mismatch", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.PostalCode = "59100" }), want: StatusAmbiguous},
		{name: "city alias", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "91000", City: "Évry"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.PostalCode, candidate.City = "91000", "Évry-Courcouronnes" }), want: StatusMatched},
		{name: "cross commune", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "13000", City: "Marseille"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.PostalCode, candidate.City = "13000", "Les Pennes-Mirabeau" }), want: StatusAmbiguous},
		{name: "unsupported type", theater: Theater{Provider: "cgr", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}, candidate: withCandidate(valid, func(candidate *Candidate) { candidate.Type = "municipality" }), want: StatusAmbiguous},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			location, err := evaluate(test.theater, "hash", []Candidate{test.candidate}, time.Now())
			if err != nil || location.Status != test.want {
				t.Fatalf("status=%q want=%q location=%+v err=%v", location.Status, test.want, location, err)
			}
		})
	}
}

func TestEvaluateKeepsHousenumberAcceptanceForEveryProvider(t *testing.T) {
	for _, provider := range []string{"ugc", "kinepolis", "pathe", "cgr"} {
		theater := Theater{Provider: provider, Address: "2 Rue du cinéma", PostalCode: "59000", City: "Lille"}
		candidate := Candidate{Longitude: 2, Latitude: 50, HasCoordinates: true, Label: "2 Rue du cinéma", Score: .70, HasScore: true, PostalCode: "59000", City: "Lille", Type: "housenumber"}
		location, err := evaluate(theater, "hash", []Candidate{candidate}, time.Now())
		if err != nil || location.Status != StatusMatched {
			t.Fatalf("provider=%q location=%+v err=%v", provider, location, err)
		}
	}
}

func TestEvaluateStoresSanitizedHighestRejectedSuggestion(t *testing.T) {
	theater := Theater{Provider: "ugc", Address: "Rue du cinéma", PostalCode: "59000", City: "Lille"}
	candidates := []Candidate{
		{Longitude: 2, Latitude: 50, HasCoordinates: true, Label: " first ", Score: .8, HasScore: true, PostalCode: " 59100 ", City: " Lille ", Type: " street "},
		{Longitude: 181, Latitude: 50, HasCoordinates: true, Label: " best ", Score: .9, HasScore: true, PostalCode: " 59200 ", City: " Tourcoing ", Type: " municipality "},
		{Longitude: 3, Latitude: 51, HasCoordinates: true, Label: "tie", Score: .9, HasScore: true, PostalCode: "59300", City: "Valenciennes", Type: "street"},
	}
	location, err := evaluate(theater, "hash", candidates, time.Now())
	if err != nil || location.Status != StatusAmbiguous || location.MatchedLabel != "best" || location.MatchScore == nil || *location.MatchScore != .9 || location.Suggestion == nil {
		t.Fatalf("location=%+v err=%v", location, err)
	}
	if location.Suggestion.Latitude != nil || location.Suggestion.Longitude != nil || location.Suggestion.PostalCode != "59200" || location.Suggestion.City != "Tourcoing" || location.Suggestion.Type != "municipality" {
		t.Fatalf("suggestion=%+v", location.Suggestion)
	}
}

func withCandidate(candidate Candidate, change func(*Candidate)) Candidate {
	change(&candidate)
	return candidate
}
