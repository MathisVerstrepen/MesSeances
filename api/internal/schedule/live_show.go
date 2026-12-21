package schedule

import (
	"sort"

	"messeances/api/internal/liveshow"
)

// LiveShow tells that a public movie is the broadcast of a stage performance.
type LiveShow struct {
	// Kind is opera, ballet, theatre, concert or show.
	Kind string `json:"kind"`
	// Institution is the performing house, null when no source names it:
	// comedie-francaise, opera-de-paris, royal-ballet-opera,
	// metropolitan-opera, bolshoi, glyndebourne, national-theatre.
	Institution *string `json:"institution"`
}

// Public live-show kinds beyond liveshow.Kind.
const (
	liveShowKindConcert = "concert"
	liveShowKindShow    = "show"
)

// classifyLiveShow tells from its sources whether a public movie is a live
// show. Most of its sources must name a performed work, and a TMDB
// documentary about an opera production is not one. Chains label ballets Opéra too, so any source
// saying ballet wins, then theatre, then opera.
func classifyLiveShow(record PublicMovieRecord, sources []PublicMovieSourceRecord) (kind, institution string) {
	if len(sources) == 0 || record.TMDBID > 0 && containsGenre(record.Genres, "documentaire") {
		return "", ""
	}
	live := 0
	kinds := make(map[liveshow.Kind]bool)
	concert := false
	institutions := make(map[liveshow.Institution]int)
	for _, source := range sources {
		show, ok := liveshow.Parse(string(source.Provider), source.Title, source.Genres)
		if !ok || show.Work == "" {
			// De la Comédie-Française names the troupe, not a performance.
			continue
		}
		live++
		kinds[show.Kind] = true
		concert = concert || containsGenre(source.Genres, "concert")
		if show.Institution != liveshow.InstitutionUnknown {
			institutions[show.Institution]++
		}
	}
	if live == 0 || live*2 < len(sources) {
		return "", ""
	}
	switch {
	case kinds[liveshow.KindBallet]:
		kind = string(liveshow.KindBallet)
	case kinds[liveshow.KindTheatre]:
		kind = string(liveshow.KindTheatre)
	case kinds[liveshow.KindOpera]:
		kind = string(liveshow.KindOpera)
	case concert:
		kind = liveShowKindConcert
	default:
		kind = liveShowKindShow
	}
	names := make([]string, 0, len(institutions))
	for name := range institutions {
		names = append(names, string(name))
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := liveshow.Institution(names[i]), liveshow.Institution(names[j])
		if institutions[a] != institutions[b] {
			return institutions[a] > institutions[b]
		}
		return names[i] < names[j]
	})
	if len(names) > 0 {
		institution = names[0]
	}
	return kind, institution
}

func containsGenre(genres []string, want string) bool {
	for _, genre := range genres {
		if liveshow.Normalize(genre) == want {
			return true
		}
	}
	return false
}

// classifyLiveShows sets the live show of every public movie from its sources.
func classifyLiveShows(data *Dataset) {
	byMovie := make(map[int64][]PublicMovieSourceRecord)
	for _, source := range data.MovieSources {
		byMovie[source.PublicMovieID] = append(byMovie[source.PublicMovieID], source)
	}
	for index := range data.PublicMovies {
		movie := &data.PublicMovies[index]
		// A show performed on site is not a broadcast.
		if !movie.nonFilm().IsFilm() {
			movie.LiveShowKind, movie.LiveShowInstitution = "", ""
			continue
		}
		movie.LiveShowKind, movie.LiveShowInstitution = classifyLiveShow(*movie, byMovie[movie.ID])
	}
}

func materializeLiveShow(record PublicMovieRecord) *LiveShow {
	if record.LiveShowKind == "" {
		return nil
	}
	show := &LiveShow{Kind: record.LiveShowKind}
	if record.LiveShowInstitution != "" {
		value := record.LiveShowInstitution
		show.Institution = &value
	}
	return show
}
