package ratings

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const allocineHead = `<html><head><meta property="og:title" content="Dune : Troisi&egrave;me partie" /></head><body>
<div class="meta-body-item meta-body-info"><span class="date blue-link"> 16 décembre 2026 </span><span class="spacer">|</span> 2h 30min <span>|</span></div>
<div class="meta-body-item meta-body-direction "><span class="light">De</span> <span>Denis Villeneuve</span>, <span>Jane Doe</span></div>
<div class="meta-body-item meta-body-original-title"><span class="light">Titre original </span><span class="dark-grey">Dune: Part Three</span></div>`

func allocineItem(title, score, count string) string {
	return `<div class="rating-item"><span class="x rating-title"> ` + title + ` </span><div><span class="stareval-note">` + score + `</span><span class="stareval-review light"> ` + count + `</span></div></div>`
}

const allocineFriends = `<div class="rating-item"><a class="rating-title" href="#">Mes amis </a><span class="stareval-note no-rating">--</span></div>`

func allocineReview(stars, outlet string) string {
	return `<div class="stareval stareval-medium"><span class="stareval-link"><div class="rating-mdl ` + stars + ` stareval-stars"><div class="star icon"></div></div></span><span class="x stareval-link stareval-link-info">` + outlet + `</span></div>`
}

func TestParseAllocine(t *testing.T) {
	want := filmPage{identity: identity{Titles: []string{"Dune : Troisième partie", "Dune: Part Three"}, Directors: []string{"Denis Villeneuve", "Jane Doe"}, Years: []int{2026}, Runtime: 150}}
	other := `<div class="rating-holder">` + allocineItem("Presse", "1,0", "3 critiques") + `</div>`
	page, err := parseAllocine([]byte(allocineHead + `<div class="rating-holder rating-holder-3">` + allocineItem("Presse", "3,9", "34 critiques") + allocineItem("Spectateurs", "4,1", "14 092 notes, 616 critiques") + allocineFriends + `</div>` + other))
	want.Ratings, want.Split = []Rating{{Kind: Press, Score: 3.9, Scale: 5, Count: 34}, {Kind: Audience, Score: 4.1, Scale: 5, Count: 14092}}, 616
	if err != nil || !reflect.DeepEqual(page, want) {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	// The titles of the press come with their scores, twice when AlloCiné counts
	// two reviews. An unreadable title drops the list, not the rating.
	press := allocineHead + `<div class="rating-holder">` + allocineItem("Presse", "3,3", "3 critiques") + `</div><div class="row reviews-press-list">`
	reviews := allocineReview("n50", "Le Monde") + allocineReview("n35", "Ouest France") + allocineReview("n20", "Ouest France")
	for body, wantReviews := range map[string][]Review{
		press + reviews + `</div>` + allocineReview("n10", "Carte d’un autre film"): {{"Le Monde", 5}, {"Ouest France", 3.5}, {"Ouest France", 2}},
		press + reviews + allocineReview("nouveau", "Elle") + `</div>`:              nil,
		press + reviews + allocineReview("n60", "Elle") + `</div>`:                  nil,
		press + reviews + allocineReview("n50", "") + `</div>`:                      nil,
	} {
		page, err := parseAllocine([]byte(body))
		if err != nil || len(page.Ratings) != 1 || page.Ratings[0].Count != 3 || !slices.Equal(page.Ratings[0].Reviews, wantReviews) {
			t.Errorf("reviews of %+v, want %+v: %v", page, wantReviews, err)
		}
	}
	page, err = parseAllocine([]byte(allocineHead + `<div class="rating-holder">` + allocineFriends + `</div>` + other))
	want.Ratings, want.Split = nil, 0
	if err != nil || !reflect.DeepEqual(page, want) {
		t.Fatalf("unrated page=%+v err=%v", page, err)
	}
	for name, body := range map[string]string{
		"other page":    `<html><head><meta property="og:title" content="AlloCiné"></head></html>`,
		"unknown score": allocineHead + `<div class="rating-holder">` + allocineItem("Presse", "bien", "34 critiques") + `</div>`,
		"unknown count": allocineHead + `<div class="rating-holder">` + allocineItem("Presse", "3,9", "beaucoup") + `</div>`,
		"untitled item": allocineHead + `<div class="rating-holder"><div class="rating-item"></div></div>`,
	} {
		if page, err := parseAllocine([]byte(body)); !errors.Is(err, errFormat) {
			t.Errorf("%s: page=%+v err=%v", name, page, err)
		}
	}
}

func TestParseUGC(t *testing.T) {
	document := func(rating string) []byte {
		return []byte(`<html><script type="application/ld+json">{"@type":"Organization"}</script><script type="application/ld+json">{"@type":"WebPage","mainEntity":{"@type":"Movie","name":"WILDWOOD","duration":"PT2H11M","datePublished":"2026-12-09","director":[{"name":"Travis Knight"}]` + rating + `}}</script></html>`)
	}
	want := filmPage{identity: identity{Titles: []string{"WILDWOOD"}, Directors: []string{"Travis Knight"}, Years: []int{2026}, Runtime: 131}}
	if page, err := parseUGC(document("")); err != nil || !reflect.DeepEqual(page, want) {
		t.Fatalf("unrated page=%+v err=%v", page, err)
	}
	want.Ratings, want.Split = []Rating{{Kind: Audience, Score: 4.4, Scale: 5, Count: 6222}}, 6222
	if page, err := parseUGC(document(`,"aggregateRating":{"ratingValue":"4.4","bestRating":"5","worstRating":"1","ratingCount":"6222"}`)); err != nil || !reflect.DeepEqual(page, want) {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if _, err := parseUGC([]byte("<html>")); !errors.Is(err, errFormat) {
		t.Fatalf("err=%v", err)
	}
}

func TestParseUGCVotes(t *testing.T) {
	document := sample(t, "ugc_votes.html")
	if votes, err := parseUGCVotes([]byte(document)); err != nil || !slices.Equal(votes, []int{0, 1, 9, 37, 53}) {
		t.Fatalf("votes=%v err=%v", votes, err)
	}
	for name, body := range map[string]string{
		"unrated film":  `<p class="p--medium">Soyez le premier à noter ce film.</p>`,
		"missing bar":   strings.Replace(document, "rating-wrapper", "", 1),
		"other order":   strings.Replace(document, `dark-blue">5<`, `dark-blue">1<`, 1),
		"no width":      strings.Replace(document, "width:53%;", "", 1),
		"wrong total":   strings.Replace(document, "width:53%;", "width:23%;", 1),
		"other content": "<title>Maintenance</title>",
	} {
		if votes, err := parseUGCVotes([]byte(body)); !errors.Is(err, errFormat) {
			t.Errorf("%s: votes=%v err=%v", name, votes, err)
		}
	}
}

func TestParseAllocineVotes(t *testing.T) {
	document := sample(t, "allocine_votes.html")
	review := `<div class="item"><span class="number-star-num">5</span></div>`
	if votes, err := parseAllocineVotes([]byte(document + review)); err != nil || !slices.Equal(votes, []int{118, 145, 162, 161, 257, 291}) {
		t.Fatalf("votes=%v err=%v", votes, err)
	}
	for name, body := range map[string]string{
		"missing star":  strings.Replace(document, `num">3<`, `num"><`, 1),
		"unknown count": strings.Replace(document, "291 critiques", "beaucoup", 1),
		"other content": "<title>AlloCiné</title>",
	} {
		if votes, err := parseAllocineVotes([]byte(body)); !errors.Is(err, errFormat) {
			t.Errorf("%s: votes=%v err=%v", name, votes, err)
		}
	}
}

func TestParseLetterboxd(t *testing.T) {
	document := sample(t, "letterboxd.html")
	want := filmPage{Settled: true, SiteID: "avengers-doomsday", Ratings: []Rating{{Kind: Audience, Score: 2.82, Scale: 5, Count: 2302912,
		Votes: []int{59968, 103123, 121959, 270368, 319364, 486791, 376168, 320284, 100442, 144445}}}}
	if page, err := parseLetterboxd([]byte(document)); err != nil || !reflect.DeepEqual(page, want) || !page.about(Film{TMDBID: 1, Title: "Other"}) {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	// Few votes come without an average, a film not out yet without votes.
	unrated := map[string]string{
		"avis-de-tempete-2026": sample(t, "letterboxd_few_votes.html"),
		"tomorrow":             `<a class="ratings" href="https://letterboxd.com/film/tomorrow/"></a>`,
	}
	for slug, body := range unrated {
		if page, err := parseLetterboxd([]byte(body)); err != nil || !reflect.DeepEqual(page, filmPage{Settled: true, SiteID: slug}) {
			t.Errorf("%s: page=%+v err=%v", slug, page, err)
		}
	}
	for name, body := range map[string]string{
		"challenge":       "<title>Just a moment...</title>",
		"no film":         `<a class="ratings" href="https://letterboxd.com/"></a>`,
		"missing bar":     strings.Replace(document, "barcolumn", "", 1),
		"unknown bar":     strings.Replace(document, "486,791 ★★★ ratings", "487K", 1),
		"bars moved":      strings.Replace(document, "486,791 ★★★ ratings", "486,791 ★★ ratings", 1),
		"wrong total":     strings.Replace(document, "486,791 ★★★ ratings", "486,792 ★★★ ratings", 1),
		"unknown average": strings.Replace(document, "Weighted average of", "About", 1),
	} {
		if page, err := parseLetterboxd([]byte(body)); !errors.Is(err, errFormat) {
			t.Errorf("%s: page=%+v err=%v", name, page, err)
		}
	}
}

// sample reads an extract of a real answer.
func sample(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func collect(results *[]Result) func(Result) error {
	return func(result Result) error { *results = append(*results, result); return nil }
}

func TestExtractPages(t *testing.T) {
	film := Film{TMDBID: 1, Title: "One", ReleaseDate: released(2026), Directors: []string{"Ada Bell"}}
	good := func(count int) filmPage {
		return filmPage{identity: identity{Titles: []string{"One"}, Directors: []string{"Ada Bell"}}, Ratings: []Rating{{Kind: Audience, Score: 4, Scale: 5, Count: count}}}
	}
	pages := map[string]filmPage{"few": good(3), "many": good(900), "unrated": {identity: good(1).identity}, "wrong": {identity: identity{Titles: []string{"Two"}}}}
	for name, tc := range map[string]struct {
		ids    []string
		status Status
		siteID string
	}{
		"most votes":           {[]string{"few", "many"}, Rated, "many"},
		"wrong then right":     {[]string{"wrong", "few"}, Rated, "few"},
		"missing then unrated": {[]string{"missing", "unrated"}, Unrated, "unrated"},
		"wrong film":           {[]string{"wrong"}, Mismatch, "wrong"},
		"missing":              {[]string{"missing"}, NotFound, "missing"},
		// An unread page may hold the rating the other one lacks.
		"broken and unrated":   {[]string{"broken", "unrated"}, Failed, "broken"},
		"pages beyond the cap": {[]string{"wrong", "wrong", "wrong", "many"}, Mismatch, "wrong"},
	} {
		film.SiteIDs = tc.ids
		var results []Result
		extract := extractPages(func(_ context.Context, id string) ([]byte, error) {
			switch id {
			case "missing":
				return nil, ErrNotFound
			case "broken":
				return nil, errors.New("unavailable")
			}
			return []byte(id), nil
		}, func(body []byte) (filmPage, error) { return pages[string(body)], nil }, nil)
		if err := extract(t.Context(), []Film{film}, collect(&results)); err != nil || len(results) != 1 || results[0].Status != tc.status || results[0].SiteID != tc.siteID {
			t.Errorf("%s: results=%+v err=%v", name, results, err)
		}
	}
}

func TestExtractPagesStops(t *testing.T) {
	films := make([]Film, 20)
	for i := range films {
		films[i] = Film{TMDBID: int64(i + 1), SiteIDs: []string{"x"}}
	}
	for name, tc := range map[string]struct{ failure, want error }{
		"refusal":            {ErrBlocked, ErrBlocked},
		"repeated failures":  {errors.New("unavailable"), errRepeatedFailures},
		"missing pages only": {ErrNotFound, nil},
	} {
		var results []Result
		requests := 0
		err := extractPages(func(context.Context, string) ([]byte, error) { requests++; return nil, tc.failure }, parseUGC, nil)(t.Context(), films, collect(&results))
		wantRequests := map[error]int{ErrBlocked: 1, errRepeatedFailures: maxFailures, nil: len(films)}[tc.want]
		if !errors.Is(err, tc.want) || requests != wantRequests {
			t.Errorf("%s: err=%v requests=%d", name, err, requests)
		}
	}
}

// The second page adds the votes to the ratings. Trouble there never costs a
// score: it ends the use of that page and the run reports it once done.
func TestExtractPagesReadsVotes(t *testing.T) {
	films := make([]Film, 20)
	for i := range films {
		films[i] = Film{TMDBID: int64(i + 1), SiteIDs: []string{"x"}}
	}
	unavailable := errors.New("unavailable")
	for name, tc := range map[string]struct {
		split    int
		failure  error
		want     error
		requests int
	}{
		"votes":             {minVotes, nil, nil, len(films)},
		"few votes":         {minVotes - 1, nil, nil, 0},
		"refusal":           {minVotes, ErrBlocked, ErrBlocked, 1},
		"repeated failures": {minVotes, unavailable, errRepeatedFailures, maxFailures},
	} {
		var results []Result
		requests := 0
		err := extractPages(func(context.Context, string) ([]byte, error) { return nil, nil }, func([]byte) (filmPage, error) {
			return filmPage{Settled: true, SiteID: "slug", Split: tc.split, Ratings: []Rating{{Kind: Press, Score: 3, Scale: 5, Count: 4}, {Kind: Audience, Score: 4, Scale: 5, Count: 90}}}, nil
		}, func(_ context.Context, siteID string) ([]int, error) {
			requests++
			if siteID != "slug" {
				t.Errorf("%s: votes of %q", name, siteID)
			}
			return []int{0, 0, 10, 60, 20}, tc.failure
		})(t.Context(), films, collect(&results))
		if !errors.Is(err, tc.want) || requests != tc.requests || len(results) != len(films) {
			t.Fatalf("%s: err=%v requests=%d results=%d", name, err, requests, len(results))
		}
		ratings := results[0].Ratings
		if results[0].Status != Rated || ratings[0].Votes != nil || (ratings[1].Votes != nil) != (requests == len(films)) {
			t.Errorf("%s: result=%+v", name, results[0])
		}
	}
}

func TestExtractSensCritique(t *testing.T) {
	films := []Film{
		{TMDBID: 1, Title: "Claude", ReleaseDate: released(2026), Directors: []string{"Clément Michel"}, SiteIDs: []string{"11"}},
		{TMDBID: 2, Title: "Karma", ReleaseDate: released(2026), SiteIDs: []string{"12"}},
		{TMDBID: 3, Title: "Serengeti", ReleaseDate: released(2022), Directors: []string{"Michael Dalton-Smith"}, SiteIDs: []string{"13"}},
		{TMDBID: 4, Title: "Gone", SiteIDs: []string{"14"}},
		{TMDBID: 5, Title: "Claude", ReleaseDate: released(2026), SiteIDs: []string{"15"}},
	}
	answer := `{"data":{
"p11":{"id":11,"universe":1,"title":"Claude","originalTitle":null,"yearOfProduction":2026,"duration":5400,"rating":5.2,"stats":{"ratingCount":167},"statsDetails":{"split":{"rating1":3,"rating2":0,"rating3":9,"rating4":20,"rating5":60,"rating6":50,"rating7":15,"rating8":6,"rating9":2,"rating10":1}},"directors":[{"name":"Clément Michel"}]},
"p12":{"id":12,"universe":1,"title":"Karma","yearOfProduction":null,"dateReleaseOriginal":"2026-00-00","frenchReleaseDate":null,"rating":null,"stats":{"ratingCount":4},"directors":null},
"p13":{"id":13,"universe":1,"title":"Serengeti","yearOfProduction":2011,"rating":6.5,"stats":{"ratingCount":90},"directors":[{"name":"Reinhard Radke"}]},
"p14":null,
"p15":{"id":15,"universe":2,"title":"Claude","yearOfProduction":2026,"rating":8,"stats":{"ratingCount":50}}}}`
	var query string
	var results []Result
	post := func(reply string) func(context.Context, []byte) ([]byte, error) {
		return func(_ context.Context, body []byte) ([]byte, error) { query = string(body); return []byte(reply), nil }
	}
	if err := extractSensCritique(t.Context(), films, post(answer), collect(&results)); err != nil {
		t.Fatal(err)
	}
	want := []Result{{1, "11", Rated, []Rating{{Kind: Audience, Score: 5.2, Scale: 10, Count: 167, Votes: []int{3, 0, 9, 20, 60, 50, 15, 6, 2, 1}}}}, {2, "12", Unrated, nil}, {3, "13", Mismatch, nil}, {4, "14", NotFound, nil}, {5, "15", Mismatch, nil}}
	if !reflect.DeepEqual(results, want) || !strings.Contains(query, "p11:product(id:11){") || !strings.Contains(query, "statsDetails{split{rating1 rating2 rating3 rating4 rating5 rating6 rating7 rating8 rating9 rating10}}") {
		t.Fatalf("results=%+v query=%s", results, query)
	}
	for name, reply := range map[string]string{
		"error": `{"errors":[{"message":"unknown field"}],"data":{}}`, "missing film": `{"data":{}}`, "not JSON": `<html>`,
		"another film": `{"data":{"p11":{"id":99}}}`,
	} {
		if err := extractSensCritique(t.Context(), films[:1], post(reply), collect(&results)); !errors.Is(err, errFormat) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	// Without the votes for every score, the rating stays alone.
	results = nil
	partial := `{"data":{"p11":{"id":11,"universe":1,"title":"Claude","yearOfProduction":2026,"rating":5.2,"stats":{"ratingCount":167},"statsDetails":{"split":{"rating1":3}},"directors":[{"name":"Clément Michel"}]}}}`
	if err := extractSensCritique(t.Context(), films[:1], post(partial), collect(&results)); err != nil || len(results) != 1 || len(results[0].Ratings) != 1 || results[0].Ratings[0].Votes != nil {
		t.Fatalf("partial votes: %+v err=%v", results, err)
	}
	// 250 films take three requests.
	many, requests := make([]Film, 250), 0
	for i := range many {
		many[i] = films[3]
	}
	if err := extractSensCritique(t.Context(), many, func(context.Context, []byte) ([]byte, error) { requests++; return []byte(answer), nil }, collect(&results)); err != nil || requests != 3 {
		t.Fatalf("requests=%d err=%v", requests, err)
	}
}

func TestExtractIMDb(t *testing.T) {
	films := []Film{{TMDBID: 1, SiteIDs: []string{"tt0000001"}}, {TMDBID: 2, SiteIDs: []string{"tt9999999"}}}
	file := func(content string) []byte {
		var buffer bytes.Buffer
		writer := gzip.NewWriter(&buffer)
		_, _ = writer.Write([]byte(content))
		_ = writer.Close()
		return buffer.Bytes()
	}
	complete := file(imdbHeader + "\ntt0000001\t5.7\t2250\ntt0000002\t6.1\t40\n")
	for name, tc := range map[string]struct {
		status int
		body   []byte
		titles int
		ok     bool
	}{
		"complete":   {200, complete, 2, true},
		"cut":        {200, complete[:len(complete)-12], 2, false},
		"few titles": {200, complete, 3, false},
		"new header": {200, file("id\trating\n"), 0, false},
		"bad score":  {200, file(imdbHeader + "\ntt0000001\t\\N\t2250\n"), 1, false},
		"not gzip":   {200, []byte("<html>"), 0, false},
		"refusal":    {403, nil, 0, false},
		"missing":    {404, nil, 0, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write(tc.body)
		}))
		var results []Result
		err := extractIMDb(t.Context(), server.Client(), server.URL, tc.titles, films, collect(&results))
		server.Close()
		if (err == nil) != tc.ok || errors.Is(err, ErrBlocked) != (tc.status == 403) || !tc.ok && len(results) > 0 {
			t.Errorf("%s: results=%+v err=%v", name, results, err)
		}
		if want := []Result{{1, "tt0000001", Rated, []Rating{{Kind: Audience, Score: 5.7, Scale: 10, Count: 2250}}}, {2, "tt9999999", Unrated, nil}}; tc.ok && !reflect.DeepEqual(results, want) {
			t.Errorf("%s: results=%+v", name, results)
		}
	}
}
