package publicmoviepg

import "testing"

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
	chosen := chooseMetadata(component, tmdbMetadata{title: "Royal Ballet & Opera 2026/27: Carmen", runtime: 0})
	if chosen.title != "Royal Ballet & Opera 2026/27: Carmen" || chosen.runtime != 190 {
		t.Fatalf("title=%q runtime=%d", chosen.title, chosen.runtime)
	}
	if chosen = chooseMetadata(component, tmdbMetadata{title: "Carmen", runtime: 210}); chosen.runtime != 210 {
		t.Fatalf("runtime=%d", chosen.runtime)
	}
}
