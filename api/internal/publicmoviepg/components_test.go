package publicmoviepg

import (
	"sort"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/liveshow"
)

var showSeason = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)

// showSource is a source listed from firstDay to lastDay after showSeason.
func showSource(provider, id, title string, runtime, firstDay, lastDay int, genres ...string) *source {
	item := &source{key: sourceKey{provider: provider, id: id}, title: title, runtime: runtime, genres: genres,
		firstSeen: showSeason.AddDate(0, 0, firstDay), lastSeen: showSeason.AddDate(0, 0, lastDay)}
	item.show, item.live = liveshow.Parse(provider, title, genres)
	return item
}

func sourceMap(items ...*source) map[sourceKey]*source {
	result := make(map[sourceKey]*source, len(items))
	for _, item := range items {
		result[item.key] = item
	}
	return result
}

// groupsOf lists each component's members as provider/id, sorted.
func groupsOf(components []*component) []string {
	result := make([]string, 0, len(components))
	for _, item := range components {
		keys := make([]string, 0, len(item.members))
		for _, member := range item.members {
			keys = append(keys, member.key.provider+"/"+member.key.id)
		}
		sort.Strings(keys)
		result = append(result, strings.Join(keys, ","))
	}
	sort.Strings(result)
	return result
}

func componentOf(components []*component, provider, id string) *component {
	for _, item := range components {
		for _, member := range item.members {
			if member.key == (sourceKey{provider: provider, id: id}) {
				return item
			}
		}
	}
	return nil
}

func assertGroups(t *testing.T, components []*component, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := groupsOf(components); strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("groups=%v want %v", got, want)
	}
}

func TestBuildComponentsJoinsOneInstitutionWorkListedTogether(t *testing.T) {
	components := buildComponents(sourceMap(
		showSource("ugc", "1", "LE CID (COMEDIE-FRANCAISE)", 140, 0, 180),
		showSource("pathe", "le-cid", "Le Cid (Comédie-Française)", 140, 10, 190),
		showSource("kinepolis", "HO1", "Comédie Française 2027 : Le Cid - Rediffusion", 140, 200, 230),
		// The same work two seasons later is another broadcast.
		showSource("veo", "2", "Le Cid (Comédie-Française)", 140, 700, 760),
		// Another institution's production of the same work stays apart.
		showSource("ugc", "3", "LE CID (OPERA DE PARIS)", 140, 0, 180),
		showSource("cgr", "4", "Ruy Blas (Comédie-Française)", 150, 0, 180),
	))
	assertGroups(t, components, "kinepolis/HO1,pathe/le-cid,ugc/1", "veo/2", "ugc/3", "cgr/4")
	if item := componentOf(components, "ugc", "1"); !item.event || item.tmdbID != 0 || item.localGroupID != 0 {
		t.Fatalf("component=%+v", item)
	}
}

func TestBuildComponentsJoinsNewSourcesToLocalGroupButNeverTwoAdministratorDecisions(t *testing.T) {
	grouped := showSource("ugc", "1", "TOSCA (THE ROYAL OPERA)", 195, 0, 120)
	grouped.localGroupID, grouped.localPrimary = 25, true
	stray := showSource("ticketingcine", "VKDMD", "The Metropolitan Opera: Così fan tutte", 0, 0, 120)
	stray.localGroupID = 25
	other := showSource("cgr", "2", "Tosca (The Royal Opera)", 195, 0, 120)
	other.localGroupID = 26
	adminMatched := showSource("scare", "3", "Tosca (The Royal Opera)", 195, 0, 120)
	adminMatched.confirmedTMDB, adminMatched.tmdbByAdmin = 7, true
	components := buildComponents(sourceMap(grouped, stray, other, adminMatched,
		showSource("cinewest", "4", "RBO 2027 TOSCA", 195, 30, 120),
		showSource("veo", "5", "Così fan tutte (Metropolitan Opera)", 237, 0, 60),
	))
	// The new chain joins the first group; the other group, the administrator's
	// TMDB match and the stray member's own event stay apart.
	assertGroups(t, components, "cinewest/4,ticketingcine/VKDMD,ugc/1", "cgr/2", "scare/3", "veo/5")
	if item := componentOf(components, "ugc", "1"); item.localGroupID != 25 || item.primary != grouped.key || item.tmdbID != 0 {
		t.Fatalf("component=%+v", item)
	}
	if item := componentOf(components, "scare", "3"); item.tmdbID != 7 {
		t.Fatalf("admin TMDB=%d", item.tmdbID)
	}
}

func TestBuildComponentsAttachesUnlabeledShowsOnlyToTheirOnlyEvent(t *testing.T) {
	components := buildComponents(sourceMap(
		showSource("ugc", "1", "MACBETH (METROPOLITAN OPERA)", 200, 0, 60),
		showSource("ugc", "2", "COSI FAN TUTTE (METROPOLITAN OPERA)", 237, 0, 60),
		showSource("cgr", "3", "Così fan tutte (The Royal Opera)", 210, 0, 200),
		showSource("ugc", "4", "DON GIOVANNI (OPERA DE PARIS)", 200, 0, 60),
		// Matches by work, runtime and listing.
		showSource("kinepolis", "K1", "Saison 26/27 : Macbeth", 200, 10, 50),
		// Two Così are listed: the runtime tells the Met's.
		showSource("kinepolis", "K2", "Saison 26/27 : Cosi Fan Tutte", 237, 10, 50),
		// A genre and the work's words.
		showSource("cineville", "C1", "DON GIOVANNI", 200, 0, 60, "Opéra"),
		// A bare title with the work's words and runtime.
		showSource("scare", "S1", "MACBETH", 205, 20, 40),
		// Too long for the Opéra de Paris broadcast: another production.
		showSource("scare", "S2", "DON GIOVANNI", 240, 0, 60, "Opéra"),
		// A film with the work's title and a film's runtime.
		showSource("veo", "F1", "Macbeth", 110, 0, 60),
		// Listed a year later.
		showSource("kinepolis", "K3", "Saison 27/28 : Macbeth", 200, 400, 450),
	))
	assertGroups(t, components,
		"kinepolis/K1,scare/S1,ugc/1", "kinepolis/K2,ugc/2", "cgr/3", "cineville/C1,ugc/4",
		"scare/S2", "veo/F1", "kinepolis/K3")
}

func TestBuildComponentsAmbiguousUnlabeledShowKeepsItsPage(t *testing.T) {
	components := buildComponents(sourceMap(
		showSource("ugc", "1", "COSI FAN TUTTE (METROPOLITAN OPERA)", 210, 0, 60),
		showSource("cgr", "2", "Così fan tutte (The Royal Opera)", 210, 0, 200),
		showSource("kinepolis", "K", "Saison 26/27 : Cosi Fan Tutte", 210, 10, 50),
	))
	assertGroups(t, components, "ugc/1", "cgr/2", "kinepolis/K")
}

func TestBuildComponentsEventKeepsAgreedTMDBMatch(t *testing.T) {
	matched := func(item *source, id int64) *source {
		item.confirmedTMDB = id
		return item
	}
	components := buildComponents(sourceMap(
		// Every source matched to 42 is a live show: the match moves with them.
		matched(showSource("megarama", "1", "Les Femmes Savantes (Comédie-Française)", 130, 0, 60), 42),
		matched(showSource("scare", "2", "LES FEMMES SAVANTES", 130, 0, 60, "Théâtre"), 42),
		showSource("ugc", "3", "LES FEMMES SAVANTES (COMEDIE-FRANCAISE)", 130, 0, 60),
		// A film shares 99 with a wrongly matched broadcast, which leaves it.
		matched(showSource("ugc", "4", "CARMEN (OPERA DE PARIS)", 180, 0, 60), 99),
		matched(showSource("pathe", "carmen", "Carmen", 100, 0, 60), 99),
		showSource("cgr", "5", "Carmen (Opéra de Paris)", 180, 0, 60),
		// A chain without genres lists the play under its bare title.
		matched(showSource("cineville", "8", "Le Cid (Comedie-Francaise)", 140, 0, 60), 5),
		matched(showSource("cinewest", "9", "LE CID", 155, 0, 60), 5),
		// Two TMDB movies for one event: none is kept.
		matched(showSource("ugc", "6", "TOSCA (THE ROYAL OPERA)", 195, 0, 60), 7),
		matched(showSource("veo", "7", "Tosca (The Royal Opera)", 195, 0, 60), 8),
	))
	assertGroups(t, components, "megarama/1,scare/2,ugc/3", "cgr/5,ugc/4", "pathe/carmen", "cineville/8,cinewest/9", "ugc/6,veo/7")
	for _, want := range []struct {
		provider, id string
		tmdb         int64
	}{{"ugc", "3", 42}, {"ugc", "4", 0}, {"pathe", "carmen", 99}, {"cinewest", "9", 5}, {"ugc", "6", 0}} {
		if got := componentOf(components, want.provider, want.id).tmdbID; got != want.tmdb {
			t.Fatalf("%s/%s tmdb=%d want %d", want.provider, want.id, got, want.tmdb)
		}
	}
}

func TestChooseMetadataNamesEventByMostSourcesWords(t *testing.T) {
	components := buildComponents(sourceMap(
		showSource("ugc", "1", "LE CID (COMEDIE-FRANCAISE)", 140, 0, 60),
		showSource("kinepolis", "K", "Comédie Française 2027 : Le Cid - Rediffusion", 140, 0, 60),
		showSource("veo", "2", "Le Cid (Comédie-Française)", 140, 0, 60),
		showSource("grandecran", "3", "Le Cid (Comédie-Française)", 140, 0, 60),
	))
	if len(components) != 1 {
		t.Fatalf("components=%d", len(components))
	}
	if chosen := chooseMetadata(components[0], tmdbMetadata{}); chosen.title != "Le Cid (Comédie-Française)" {
		t.Fatalf("title=%q", chosen.title)
	}
}
