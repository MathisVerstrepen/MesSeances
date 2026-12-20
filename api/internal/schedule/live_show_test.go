package schedule

import "testing"

func liveShowSource(provider Provider, title string, genres ...string) PublicMovieSourceRecord {
	return PublicMovieSourceRecord{Provider: provider, Title: title, Genres: genres}
}

func TestClassifyLiveShow(t *testing.T) {
	tests := []struct {
		name              string
		record            PublicMovieRecord
		sources           []PublicMovieSourceRecord
		kind, institution string
	}{
		{"film", PublicMovieRecord{}, []PublicMovieSourceRecord{liveShowSource(ProviderUGC, "LE CID")}, "", ""},
		{"comédie-française", PublicMovieRecord{}, []PublicMovieSourceRecord{
			liveShowSource(ProviderUGC, "LE CID (COMEDIE-FRANCAISE)"),
			liveShowSource(ProviderKinepolis, "Comédie Française 2027 : Le Cid - Rediffusion", "Drame"),
			liveShowSource(ProviderCinewest, "LE CID"),
		}, "theatre", "comedie-francaise"},
		// Chains label ballets Opéra: one Ballet genre wins.
		{"ballet labelled opera", PublicMovieRecord{}, []PublicMovieSourceRecord{
			liveShowSource(ProviderCineville, "La Bayadere (Opera de Paris)", "Opéra"),
			liveShowSource(ProviderGrandEcran, "La Bayadère (Opéra de Paris)", "Ballet"),
		}, "ballet", "opera-de-paris"},
		{"met season label", PublicMovieRecord{}, []PublicMovieSourceRecord{
			liveShowSource(ProviderKinepolis, "Saison 26/27 : Macbeth"),
			liveShowSource(ProviderPathe, "Macbeth (MET)"),
		}, "opera", "metropolitan-opera"},
		{"live viewing concert", PublicMovieRecord{}, []PublicMovieSourceRecord{
			liveShowSource(ProviderPathe, "BTS WORLD TOUR 'ARIRANG' IN JAKARTA: LIVE VIEWING", "Concert", "Musique"),
		}, "concert", ""},
		{"stage show", PublicMovieRecord{}, []PublicMovieSourceRecord{liveShowSource(ProviderCGR, "Artus - Le Show XXL au cinéma", "Spectacle")}, "show", ""},
		// One opera-labelled source among films does not make a live show.
		{"mostly films", PublicMovieRecord{}, []PublicMovieSourceRecord{
			liveShowSource(ProviderPathe, "Don Giovanni", "Opera"),
			liveShowSource(ProviderUGC, "DON GIOVANNI"),
			liveShowSource(ProviderCGR, "Don Giovanni"),
		}, "", ""},
		{"tmdb documentary", PublicMovieRecord{TMDBID: 1, Genres: []string{"Documentaire"}}, []PublicMovieSourceRecord{liveShowSource(ProviderPathe, "INDES GALANTES", "Opera")}, "", ""},
		{"troupe documentary", PublicMovieRecord{}, []PublicMovieSourceRecord{liveShowSource(ProviderUGC, "DE LA COMÉDIE-FRANÇAISE")}, "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, institution := classifyLiveShow(test.record, test.sources)
			if kind != test.kind || institution != test.institution {
				t.Fatalf("kind=%q institution=%q want %q %q", kind, institution, test.kind, test.institution)
			}
		})
	}
}

func TestMaterializePublicMovieLiveShow(t *testing.T) {
	if item := materializePublicMovie(PublicMovieRecord{ID: 1, Title: "Film"}); item.LiveShow != nil {
		t.Fatalf("film live show=%+v", item.LiveShow)
	}
	item := materializePublicMovie(PublicMovieRecord{ID: 2, Title: "Tosca", LiveShowKind: "opera"})
	if item.LiveShow == nil || item.LiveShow.Kind != "opera" || item.LiveShow.Institution != nil {
		t.Fatalf("live show=%+v", item.LiveShow)
	}
	item = materializePublicMovie(PublicMovieRecord{ID: 3, Title: "Le Cid", LiveShowKind: "theatre", LiveShowInstitution: "comedie-francaise"})
	if item.LiveShow == nil || item.LiveShow.Institution == nil || *item.LiveShow.Institution != "comedie-francaise" {
		t.Fatalf("live show=%+v", item.LiveShow)
	}
}
