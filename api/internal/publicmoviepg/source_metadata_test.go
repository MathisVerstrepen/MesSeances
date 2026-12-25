package publicmoviepg

import (
	"testing"

	"messeances/api/internal/liveshow"
)

func titledSource(provider, id, title string, runtime int) *source {
	return &source{key: sourceKey{provider: provider, id: id}, title: title, runtime: runtime}
}

func TestChooseMetadataSpellsSourceTitleWithLowerCaseAndAccents(t *testing.T) {
	component := &component{members: []*source{
		titledSource("veo", "1000049803", "Eugène Onéguine (Opéra de Paris)", 150),
		titledSource("pathe", "eugene-oneguine-55311", "EUGÈNE ONÉGUINE (Opéra National de Paris)", 150),
		titledSource("cineville", "2026004351", "Eugene Oneguine (Opera de Paris)", 150),
		titledSource("ugc", "18508", "EUGENE ONEGUINE (OPERA DE PARIS)", 160),
		titledSource("kinepolis", "HO00016511", "Saison 2027 : Eugène Onéguine", 160),
	}}
	chosen := chooseMetadata(component, tmdbMetadata{})
	if chosen.title != "Eugène Onéguine (Opéra de Paris)" || chosen.runtime != 150 {
		t.Fatalf("title=%q runtime=%d", chosen.title, chosen.runtime)
	}
}

func TestSourceTitleKeepsTheFirstSourceWords(t *testing.T) {
	tests := []struct {
		name    string
		members []*source
		want    string
	}{
		{"local primary words win", []*source{
			titledSource("ugc", "1", "LE CID (COMEDIE-FRANCAISE)", 140),
			{key: sourceKey{provider: "pathe", id: "le-cid"}, title: "LE CID", runtime: 140, localPrimary: true},
			titledSource("veo", "2", "Le Cid", 140),
		}, "Le Cid"},
		{"other words never replace", []*source{
			titledSource("ugc", "1", "LE CID (COMEDIE-FRANCAISE)", 140),
			titledSource("veo", "2", "Le Cid", 140),
		}, "LE CID (COMEDIE-FRANCAISE)"},
		{"punctuation and apostrophes", []*source{
			titledSource("ugc", "1", "L HISTOIRE DE MANON (THE ROYAL BALLET)", 180),
			titledSource("cinemovida", "2", "L’Histoire de Manon (The Royal Ballet)", 180),
		}, "L’Histoire de Manon (The Royal Ballet)"},
		{"ligatures", []*source{
			titledSource("ugc", "1", "SOEURS DE COEUR", 90),
			titledSource("pathe", "soeurs", "Sœurs de cœur", 90),
		}, "Sœurs de cœur"},
		{"accents after case", []*source{
			titledSource("ugc", "1", "Les Femmes Savantes (Comedie-Francaise)", 130),
			titledSource("cineville", "2", "LES FEMMES SAVANTES (COMÉDIE-FRANÇAISE)", 130),
			titledSource("veo", "3", "Les Femmes Savantes (Comédie-Française)", 130),
		}, "Les Femmes Savantes (Comédie-Française)"},
		{"equal spelling keeps order", []*source{
			titledSource("grandecran", "1", "Les Femmes Savantes (Comédie-Française)", 130),
			titledSource("pathe", "2", "Les femmes savantes (Comédie-Française)", 130),
		}, "Les Femmes Savantes (Comédie-Française)"},
		{"spaces collapse", []*source{
			titledSource("ugc", "1", "LA BAYADERE (OPERA DE PARIS)", 140),
			titledSource("veo", "2", " La Bayadère  (Opéra de Paris)", 140),
		}, "La Bayadère (Opéra de Paris)"},
		{"single no-break space kept", []*source{
			titledSource("veo", "1", "Les vampires\u202f: pourquoi ces buveurs de sang sont-ils si fascinants\u00a0?", 60),
		}, "Les vampires\u202f: pourquoi ces buveurs de sang sont-ils si fascinants\u00a0?"},
		{"blank titles skipped", []*source{
			titledSource("ugc", "1", "  ", 90),
			titledSource("veo", "2", "Film", 90),
		}, "Film"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if chosen := chooseMetadata(&component{members: test.members}, tmdbMetadata{}); chosen.title != test.want {
				t.Fatalf("title=%q want=%q", chosen.title, test.want)
			}
		})
	}
}

func TestCommonSourceRuntime(t *testing.T) {
	tests := []struct {
		name     string
		runtimes []int
		want     int
	}{
		{"most sources", []int{160, 150, 160, 150, 150}, 150},
		{"tie keeps metadata order", []int{160, 150}, 160},
		{"unknown runtimes ignored", []int{0, 0, 95}, 95},
		{"unknown", []int{0, 0}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			members := make([]*source, len(test.runtimes))
			for index, runtime := range test.runtimes {
				members[index] = titledSource("veo", string(rune('a'+index)), "Film", runtime)
			}
			if got := chooseMetadata(&component{members: members}, tmdbMetadata{}).runtime; got != test.want {
				t.Fatalf("runtime=%d want=%d", got, test.want)
			}
		})
	}
}

func TestChooseMetadataTMDBTitleAndRuntimeStillWin(t *testing.T) {
	component := &component{tmdbID: 42, members: []*source{
		titledSource("ugc", "1", "RBO 2026 CARMEN", 200),
		titledSource("veo", "2", "Rbo 2026 Carmen", 190),
		titledSource("scare", "3", "Rbo 2026 Carmen", 190),
	}}
	for _, item := range component.members {
		item.show, item.live = liveshow.Parse(item.key.provider, item.title, item.genres)
	}
	chosen := chooseMetadata(component, tmdbMetadata{title: "Royal Ballet & Opera 2026/27: Carmen", runtime: 0})
	if chosen.title != "Royal Ballet & Opera 2026/27: Carmen" || chosen.runtime != 190 {
		t.Fatalf("title=%q runtime=%d", chosen.title, chosen.runtime)
	}
	if chosen = chooseMetadata(component, tmdbMetadata{title: "Carmen", runtime: 210}); chosen.runtime != 210 {
		t.Fatalf("runtime=%d", chosen.runtime)
	}
}

func TestChooseMetadataPrefersTheTitleCinemasAgreeOn(t *testing.T) {
	tmdbTitle := func(title, original, language string) tmdbMetadata {
		return tmdbMetadata{title: title, originalTitle: original, originalLanguage: &language}
	}
	untranslated := tmdbTitle("Trefliki ratują Święta", "Trefliki ratują Święta", "pl")
	misnamed := tmdbTitle("Le Vaisseau fantôme", "風の谷のナウシカ", "ja")
	tests := []struct {
		name    string
		tmdb    tmdbMetadata
		sources []string
		want    string
	}{
		{"no French title", untranslated, []string{"IL FAUT SAUVER NOEL !", "Il faut sauver Noël"}, "Il faut sauver Noël"},
		{"no French title, one source", untranslated, []string{"Il faut sauver Noël"}, untranslated.title},
		{"no French title, one source uses it", untranslated, []string{"Il faut sauver Noël", "Il faut sauver Noël", "TREFLIKI RATUJA SWIETA"}, untranslated.title},
		{"no French title, no majority", untranslated, []string{"Il faut sauver Noël", "Il faut sauver Noël", "Sauver Noël", "Noël"}, untranslated.title},
		{"no French title, event prefix outvoted", untranslated, []string{"Ma mini-séance Il faut sauver Noël", "Il faut sauver Noël", "IL FAUT SAUVER NOEL"}, "Il faut sauver Noël"},
		{"wrong French title", misnamed, []string{"NAUSICAA DE LA VALLEE DU VENT", "Nausicaä de la vallée du vent", "Nausicaa de la vallée du vent"}, "Nausicaä de la vallée du vent"},
		{"French title, two sources", misnamed, []string{"Nausicaä de la vallée du vent", "Nausicaä de la vallée du vent"}, misnamed.title},
		{"French film under its English title", tmdbTitle("The human factor", "Le facteur humain", "fr"), []string{"Le Facteur Humain", "LE FACTEUR HUMAIN", "Le Facteur Humain"}, "Le Facteur Humain"},
		{"French film, two sources", tmdbTitle("Mr. Klein", "Mr. Klein", "fr"), []string{"Monsieur Klein", "Monsieur Klein"}, "Mr. Klein"},
		{"words added", tmdbTitle("Spectre", "Spectre", "en"), []string{"007 SPECTRE", "007 Spectre"}, "Spectre"},
		{"words dropped", tmdbTitle("Jim Queen à la recherche de la Chloroqueer", "Jim Queen à la recherche de la Chloroqueer", "fr"), []string{"Jim Queen", "Jim Queen", "JIM QUEEN"}, "Jim Queen à la recherche de la Chloroqueer"},
		{"ampersand", tmdbTitle("Thelma & Louise", "Thelma & Louise", "en"), []string{"Thelma et Louise", "THELMA ET LOUISE"}, "Thelma & Louise"},
		{"split word", tmdbTitle("The DiamondDust Rebellion", "The DiamondDust Rebellion", "ja"), []string{"The Diamond Dust Rebellion", "The Diamond Dust Rebellion"}, "The DiamondDust Rebellion"},
		{"letters without an accent", tmdbTitle("Çatlı 2", "Çatlı 2", "tr"), []string{"CATLI 2", "CATLI 2"}, "Çatlı 2"},
		{"no source title", untranslated, []string{"", " "}, untranslated.title},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			members := make([]*source, len(test.sources))
			for index, title := range test.sources {
				members[index] = titledSource("veo", string(rune('a'+index)), title, 90)
			}
			if got := chooseMetadata(&component{tmdbID: 42, members: members}, test.tmdb).title; got != test.want {
				t.Fatalf("title=%q want=%q", got, test.want)
			}
		})
	}
}

func TestChooseMetadataPrefersTheRuntimeCinemasAgreeOn(t *testing.T) {
	tests := []struct {
		name    string
		tmdb    int
		sources []int
		want    int
	}{
		{"programme named after its short", 7, []int{41, 41}, 41},
		{"programme, one source", 2, []int{37}, 37},
		{"programme, some sources time the short", 26, []int{26, 26, 44, 44, 44, 45, 0}, 44},
		{"programme, most sources time the short", 26, []int{26, 26, 26, 44, 44}, 26},
		{"short, one source times it shorter", 25, []int{9}, 25},
		{"short, close runtime", 26, []int{36}, 26},
		{"wrong feature runtime", 90, []int{117, 117, 118}, 117},
		{"feature shorter in cinemas", 95, []int{81, 82, 81, 0}, 81},
		{"feature, two sources", 90, []int{117, 117}, 90},
		{"feature, no majority", 153, []int{182, 182, 182, 153, 153, 153}, 153},
		{"feature, close runtime", 100, []int{110, 110, 110}, 100},
		{"no source runtime", 7, []int{0, 0}, 7},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			members := make([]*source, len(test.sources))
			for index, runtime := range test.sources {
				members[index] = titledSource("veo", string(rune('a'+index)), "Film", runtime)
			}
			if got := chooseMetadata(&component{tmdbID: 42, members: members}, tmdbMetadata{title: "Film", runtime: test.tmdb}).runtime; got != test.want {
				t.Fatalf("runtime=%d want=%d", got, test.want)
			}
		})
	}

	live := titledSource("ugc", "1", "RBO 2026 CARMEN", 190)
	live.live = true
	members := []*source{live, titledSource("veo", "2", "Carmen", 190), titledSource("scare", "3", "Carmen", 190)}
	if got := chooseMetadata(&component{tmdbID: 42, members: members}, tmdbMetadata{title: "Carmen", runtime: 210}).runtime; got != 210 {
		t.Fatalf("live show runtime=%d", got)
	}
}
