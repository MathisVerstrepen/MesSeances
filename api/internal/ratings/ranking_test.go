package ratings

import (
	"encoding/json"
	"os"
	"testing"
)

// The website computes the same averages: web/tests/movieRatings.test.ts.
func TestScoresAverageLikeTheWebsite(t *testing.T) {
	fixture, err := os.ReadFile("../../../web/tests/fixtures/rating-averages.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name    string
		Ratings []Published
		Weights Weights
		Average *float64
	}
	if err := json.Unmarshal(fixture, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("cases=%d err=%v", len(cases), err)
	}
	for _, test := range cases {
		index := Index{}
		for _, rating := range test.Ratings {
			for _, known := range publishedRatings {
				if known.key == rating.Key {
					index.Add(1, known.source, rating.Kind, rating.Score, rating.Scale, rating.Count)
				}
			}
		}
		score, rated := index.Scores(test.Weights)(1)
		if rated != (test.Average != nil) || rated && score.Average != *test.Average {
			t.Errorf("%s: %+v rated=%v", test.Name, score, rated)
		}
	}
}

func TestScoresRankFilms(t *testing.T) {
	index := Index{}
	index.Add(1, "imdb", Audience, 9.2, 10, 40) // One site and few votes.
	index.Add(2, "ugc", Audience, 4.4, 5, 5000) // UGC is generous, SensCritique is not.
	index.Add(3, "senscritique", Audience, 8.4, 10, 5000)
	index.Add(4, "imdb", Audience, 5, 10, 5000)
	for source, score := range map[string]float64{"imdb": 8.4, "senscritique": 7.8} {
		index.Add(5, source, Audience, score, 10, 5000)
	}
	index.Add(6, "metacritic", Audience, 9, 10, 5000)
	order := func(weights Weights, films ...int64) {
		t.Helper()
		scores := index.Scores(weights)
		for i := 1; i < len(films); i++ {
			before, _ := scores(films[i-1])
			after, _ := scores(films[i])
			if before.Rank <= after.Rank {
				t.Errorf("film %d (%+v) should come before film %d (%+v)", films[i-1], before, films[i], after)
			}
		}
	}
	order(Weights{}, 5, 3, 2, 1, 4)
	if _, rated := index.Scores(Weights{})(6); rated {
		t.Error("a site no longer shown counts")
	}
	// The same weight everywhere changes nothing, whichever it is.
	once, _ := index.Scores(Weights{})(5)
	if halved, _ := index.Scores(Weights{Half: Keys()})(5); halved != once {
		t.Errorf("halved=%+v once=%+v", halved, once)
	}
}
