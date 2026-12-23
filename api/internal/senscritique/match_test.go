package senscritique

import (
	"maps"
	"testing"
)

func TestTitleKey(t *testing.T) {
	for title, want := range map[string]string{
		"L’Affaire Marie-Claire":            "laffairemarieclaire",
		"laffaire_marie_claire":             "laffairemarieclaire",
		"avatar_la_voie_de_l_eau":           "avatarlavoiedeleau",
		"Avatar : La Voie de l'eau":         "avatarlavoiedeleau",
		"Cœur secret":                       "coeursecret",
		"Méli-Mélo":                         "melimelo",
		"15/18":                             "1518",
		"Follement(e)":                      "follemente",
		"Роман 2":                           "",
		"千と千尋の神隠し":                          "",
		" !? ":                              "",
		"Astérix :\u00a0Le Royaume – Nubie": "asterixleroyaumenubie",
	} {
		if got := titleKey(title); got != want {
			t.Errorf("titleKey(%q)=%q want %q", title, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	films := []Film{
		{1, "Claude"},          // Only page with this title.
		{2, "Jupiter"},         // Homonyms.
		{3, "Jupiter"},         // Named by Wikidata despite its homonyms.
		{4, "Absent"},          // No page.
		{5, "Le Procès"},       // Two films claim
		{6, "Le Procès"},       // the same page.
		{7, "Nosferatu"},       // Its page belongs to film 8 on Wikidata.
		{8, "Nosferatu le v."}, // Named by Wikidata.
		{9, "Роман"},           // No usable title.
		{10, "L'Eau"},          // Listed twice with the same ID.
	}
	index := newTitleIndex(films)
	for _, page := range []struct {
		slug string
		id   int64
	}{{"claude", 11}, {"jupiter", 21}, {"jupiter", 22}, {"Le_Proces", 51}, {"nosferatu", 81}, {"l_eau", 101}, {"leau", 101}, {"other", 99}, {"_", 98}} {
		index.add(page.slug, page.id)
	}
	got := resolve(films, map[int64]int64{3: 22, 8: 81, 500: 5000}, index)
	want := map[int64]int64{1: 11, 3: 22, 8: 81, 10: 101}
	if !maps.Equal(got, want) {
		t.Fatalf("resolved=%v want %v", got, want)
	}
}
