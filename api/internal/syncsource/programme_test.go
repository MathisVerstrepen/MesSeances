package syncsource

import "testing"

func TestSourcePlace(t *testing.T) {
	for _, test := range []struct {
		name, params string
		want         Place
		text         string
	}{
		{"Le Star (Strasbourg)", `{}`, Place{City: "Strasbourg"}, "Strasbourg"},
		{"Rex (salle 2) (Foix)", ``, Place{City: "Foix"}, "Foix"},
		{"Le Rex (Foix)", `{"address":"1 rue du Rex","postal_code":"09000","city":"FOIX","name":"Le Rex"}`, Place{"1 rue du Rex", "09000", "FOIX"}, "1 rue du Rex, 09000 FOIX"},
		{"Le Rex", `{"note":"x"}`, Place{}, ""},
		{"Le Rex (Foix)", `{"address":1,"city":"Pau"}`, Place{City: "Foix"}, "Foix"},
	} {
		place := Source{Name: test.name, Params: []byte(test.params)}.Place()
		if place != test.want || place.String() != test.text {
			t.Errorf("%s %s: %+v %q", test.name, test.params, place, place)
		}
	}
}
