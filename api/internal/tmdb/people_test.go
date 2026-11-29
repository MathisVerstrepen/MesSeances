package tmdb

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSearchDirectorsKeepsDirectingPeople(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/search/person" || r.URL.Query().Get("query") != "villeneuve" || r.URL.Query().Get("include_adult") != "false" {
			t.Errorf("request=%s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"results":[{"id":137427,"name":"Denis  Villeneuve","known_for_department":"Directing"},{"id":3,"name":"Actor","known_for_department":"Acting"},{"id":137427,"name":"Denis Villeneuve","known_for_department":"Directing"},{"id":4,"name":" ","known_for_department":"Directing"}]}`))
	}, "secret")
	people, err := client.SearchDirectors(t.Context(), "villeneuve")
	if err != nil || len(people) != 1 || people[0] != (Person{ID: 137427, Name: "Denis Villeneuve"}) {
		t.Fatalf("people=%+v err=%v", people, err)
	}
}

func TestSearchDirectorsRejectsInvalidIdentity(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"id":0,"name":"Nobody","known_for_department":"Directing"}]}`))
	}, "secret")
	if _, err := client.SearchDirectors(t.Context(), "nobody"); err == nil {
		t.Fatal("invalid person accepted")
	}
}

func TestSelectDirectorsIgnoresMalformedCredits(t *testing.T) {
	for _, raw := range []string{``, `null`, `[]`, `{"crew":"bad"}`, `{"crew":[{"id":"1","name":"A","job":"Director"}]}`} {
		if got := selectDirectors(json.RawMessage(raw)); len(got) != 0 {
			t.Fatalf("credits %q -> %+v", raw, got)
		}
	}
	crew := `{"crew":[`
	for i := 1; i <= 20; i++ {
		if i > 1 {
			crew += ","
		}
		crew += `{"id":` + itoa(i) + `,"name":"Director ` + itoa(i) + `","job":"Director"}`
	}
	crew += `]}`
	if got := selectDirectors(json.RawMessage(crew)); len(got) != maxDirectors || got[0].ID != 1 || got[15].ID != 16 {
		t.Fatalf("directors=%+v", got)
	}
}

func itoa(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
