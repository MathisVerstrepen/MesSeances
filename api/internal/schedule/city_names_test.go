package schedule

import (
	"errors"
	"testing"
)

func TestCityDisplayNamePrefersTheBestWrittenSpelling(t *testing.T) {
	for _, test := range []struct {
		labels []string
		want   string
	}{
		{labels: []string{"CRETEIL", "Créteil"}, want: "Créteil"},
		{labels: []string{"Nimes", "Nîmes"}, want: "Nîmes"},
		{labels: []string{"ROSNY SOUS BOIS", "Rosny-sous-Bois"}, want: "Rosny-sous-Bois"},
		{labels: []string{"Châlons en Champagne", "Châlons-en-Champagne"}, want: "Châlons-en-Champagne"},
		{labels: []string{"La-Roche-Sur-Yon", "La Roche-sur-Yon"}, want: "La Roche-sur-Yon"},
		{labels: []string{" Lille ", "LILLE", " lille "}, want: "Lille"},
		{labels: []string{"  Paris   10e arrondissement "}, want: "Paris 10e arrondissement"},
		{labels: []string{"", "  "}, want: ""},
	} {
		if got := cityDisplayName(test.labels); got != test.want {
			t.Errorf("cityDisplayName(%q)=%q want %q", test.labels, got, test.want)
		}
	}
	// The choice never depends on the order providers listed labels in.
	if forward, reverse := cityDisplayName([]string{"Evry", "Évry"}), cityDisplayName([]string{"Évry", "Evry"}); forward != "Évry" || reverse != forward {
		t.Fatalf("forward=%q reverse=%q", forward, reverse)
	}
}

func TestCapitalOnlyCityNamesGetFrenchTitleCase(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{name: "LILLE", want: "Lille"},
		{name: "PARIS", want: "Paris"},
		{name: "VILLENEUVE D'ASCQ", want: "Villeneuve-d'Ascq"},
		{name: "SAINT GERMAIN EN LAYE", want: "Saint-Germain-en-Laye"},
		{name: "AULNAY SOUS BOIS", want: "Aulnay-sous-Bois"},
		{name: "ENGHIEN-LES-BAINS", want: "Enghien-les-Bains"},
		{name: "LE CHESNAY", want: "Le Chesnay"},
		{name: "L'ISLE ADAM", want: "L'Isle-Adam"},
		{name: "MONTIGNY-LE-BRETONNEUX", want: "Montigny-le-Bretonneux"},
		{name: "PARIS 10E ARRONDISSEMENT", want: "Paris 10e Arrondissement"},
		{name: "ÉVRY", want: "Évry"},
	} {
		if got := cityDisplayName([]string{test.name}); got != test.want {
			t.Errorf("cityDisplayName(%q)=%q want %q", test.name, got, test.want)
		}
	}
}

func TestCitySpellingsMergeIntoOneNormalizedCity(t *testing.T) {
	data := testDataset()
	data.Theaters[0].City = "CRETEIL"
	data.Theaters[1].City = "Créteil"
	data.Theaters[2].City = "LILLE"
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}

	inventory := service.Cities()
	got := map[string]int{}
	for _, item := range inventory.Items {
		got[item.Name+":"+item.Slug] = len(item.Theaters)
	}
	if len(got) != 2 || got["Créteil:creteil"] != 2 || got["Lille:lille"] != 1 {
		t.Fatalf("cities=%v", got)
	}

	for _, theater := range service.Theaters(TheaterCatalogQuery{City: "CRÉTEIL"}) {
		if theater.City != "Créteil" || theater.CitySlug != "creteil" {
			t.Fatalf("theater=%+v", theater)
		}
	}
	if theaters := service.Theaters(TheaterCatalogQuery{City: "creteil"}); len(theaters) != 2 {
		t.Fatalf("slug filter returned %d theaters", len(theaters))
	}

	// Links indexed before the merge keep working; spellings stay rejected.
	for _, slug := range []string{"creteil", "creteil--3e9b9ea8", "creteil--c7b1ef7a"} {
		detail, err := service.City(slug)
		if err != nil || detail.City != (City{Name: "Créteil", Slug: "creteil"}) || len(detail.Theaters) != 2 {
			t.Fatalf("City(%q)=%+v err=%v", slug, detail.City, err)
		}
	}
	var notFound *NotFoundError
	for _, slug := range []string{"Créteil", "CRETEIL", "creteil--zz", "paris--3e9b9ea8"} {
		if _, err := service.City(slug); !errors.As(err, &notFound) {
			t.Fatalf("City(%q) err=%v", slug, err)
		}
	}

	result, err := service.MovieShowtimes(MovieShowtimesQuery{Slug: "ugc-film-200", Date: "2026-08-15"})
	if err != nil {
		t.Fatal(err)
	}
	for _, theater := range result.Theaters {
		if theater.City != "Créteil" {
			t.Fatalf("movie showtimes theater city=%q", theater.City)
		}
	}
}

func TestArrondissementsBelongToTheirCity(t *testing.T) {
	labels := []string{
		"Paris", "Paris 1er arrondissement", "PARIS 10E ARRONDISSEMENT", " Paris  5ème  arr. ", "Paris 05", "Paris 20e",
		"Lyon 4e arrondissement", "Marseille 16e Arrondissement",
		"Paris 21e arrondissement", "Lyon 10e arrondissement", "Paris-la-Defense", "Parisot", "Saint-Ouen 1er arrondissement",
	}
	theaters := make([]TheaterRecord, len(labels))
	for i, label := range labels {
		theaters[i].City = label
	}
	want := []City{
		{Name: "Paris", Slug: "paris"}, {Name: "Paris", Slug: "paris"}, {Name: "Paris", Slug: "paris"}, {Name: "Paris", Slug: "paris"}, {Name: "Paris", Slug: "paris"}, {Name: "Paris", Slug: "paris"},
		{Name: "Lyon", Slug: "lyon"}, {Name: "Marseille", Slug: "marseille"},
		{Name: "Paris 21e arrondissement", Slug: "paris-21e-arrondissement"}, {Name: "Lyon 10e arrondissement", Slug: "lyon-10e-arrondissement"},
		{Name: "Paris-la-Defense", Slug: "paris-la-defense"}, {Name: "Parisot", Slug: "parisot"}, {Name: "Saint-Ouen 1er arrondissement", Slug: "saint-ouen-1er-arrondissement"},
	}
	for i, city := range TheaterCityIdentities(theaters) {
		if city != want[i] {
			t.Errorf("%q=%+v want %+v", labels[i], city, want[i])
		}
	}
}

func TestArrondissementLinksResolveToTheirCity(t *testing.T) {
	data := testDataset()
	data.Theaters[0].City = "PARIS"
	data.Theaters[1].City = "Paris 10e arrondissement"
	data.Theaters[2].City = "Lyon 4e arrondissement"
	service, err := NewService(newTestSource(data), ServiceOptions{Now: testServiceNow})
	if err != nil {
		t.Fatal(err)
	}
	if inventory := service.Cities(); len(inventory.Items) != 2 {
		t.Fatalf("cities=%+v", inventory.Items)
	}
	// Pages indexed before the merge, including arrondissements without any
	// cinema left, resolve to the city so the site can redirect them.
	for _, slug := range []string{"paris", "paris-10e-arrondissement", "paris-1er-arrondissement"} {
		detail, err := service.City(slug)
		if err != nil || detail.City != (City{Name: "Paris", Slug: "paris"}) || len(detail.Theaters) != 2 {
			t.Fatalf("City(%q)=%+v err=%v", slug, detail.City, err)
		}
		programme, err := service.CityProgramme(CityProgrammeQuery{Slug: slug})
		if err != nil || programme.City != detail.City || len(programme.Theaters) != 2 {
			t.Fatalf("CityProgramme(%q)=%+v err=%v", slug, programme.City, err)
		}
	}
	for _, city := range []string{"paris", "paris-10e-arrondissement", "Paris 10e arrondissement"} {
		if theaters := service.Theaters(TheaterCatalogQuery{City: city}); len(theaters) != 2 || theaters[0].City != "Paris" || theaters[1].CitySlug != "paris" {
			t.Fatalf("Theaters(%q)=%+v", city, theaters)
		}
	}
	var notFound *NotFoundError
	for _, slug := range []string{"Paris 10e arrondissement", "paris-21e-arrondissement", "marseille-1er-arrondissement"} {
		if _, err := service.City(slug); !errors.As(err, &notFound) {
			t.Fatalf("City(%q) err=%v", slug, err)
		}
	}
}

func TestNonLatinCityNamesNeverMerge(t *testing.T) {
	identities := TheaterCityIdentities([]TheaterRecord{{City: "東京"}, {City: "大阪"}, {City: "Σ"}, {City: "ς"}})
	if identities[0].Slug == identities[1].Slug || identities[2] != identities[3] {
		t.Fatalf("identities=%v", identities)
	}
}
