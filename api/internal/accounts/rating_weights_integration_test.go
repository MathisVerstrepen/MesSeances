package accounts

import (
	"errors"
	"reflect"
	"testing"

	"messeances/api/internal/ratings"
)

func TestRatingWeightsIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "one@example.com", "weights_one")
	two := f.complete(t, "two@example.com", "weights_two")
	defaults := RatingWeights{Ignored: []string{}, Half: []string{}, Double: []string{}}

	view, err := f.service.RatingWeights(ctx, one.Cookie.Token)
	if err != nil || view.Username != "weights_one" || !reflect.DeepEqual(view.RatingWeights, defaults) {
		t.Fatalf("default view %+v: %v", view, err)
	}
	for _, invalid := range []RatingWeights{{Ignored: []string{"metacritic"}}, {Half: []string{""}}, {Half: []string{"ugc"}, Double: []string{"ugc"}}, {Ignored: ratings.Keys()}} {
		if _, err := f.service.SaveRatingWeights(ctx, one.Cookie.Token, "weights_one", invalid); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%+v accepted: %v", invalid, err)
		}
	}
	if _, err := f.service.SaveRatingWeights(ctx, two.Cookie.Token, "weights_one", defaults); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner", err)
	}
	chosen := RatingWeights{Ignored: []string{"letterboxd", "ugc"}, Half: []string{"imdb"}, Double: []string{"allocine_press"}}
	want := RatingWeights{Ignored: []string{"ugc", "letterboxd"}, Half: []string{"imdb"}, Double: []string{"allocine_press"}}
	if view, err = f.service.SaveRatingWeights(ctx, one.Cookie.Token, "weights_one", chosen); err != nil || !reflect.DeepEqual(view.RatingWeights, want) {
		t.Fatalf("saved %+v: %v", view, err)
	}
	if view, err = f.service.RatingWeights(ctx, one.Cookie.Token); err != nil || !reflect.DeepEqual(view.RatingWeights, want) {
		t.Fatalf("read back %+v: %v", view, err)
	}
	if other, err := f.service.RatingWeights(ctx, two.Cookie.Token); err != nil || !reflect.DeepEqual(other.RatingWeights, defaults) {
		t.Fatal("weights leaked across accounts", other, err)
	}
	if view, err = f.service.SaveRatingWeights(ctx, one.Cookie.Token, "weights_one", RatingWeights{Double: []string{"ugc"}}); err != nil || !reflect.DeepEqual(view.RatingWeights, RatingWeights{Ignored: []string{}, Half: []string{}, Double: []string{"ugc"}}) {
		t.Fatalf("replaced %+v: %v", view, err)
	}
	if view, err = f.service.SaveRatingWeights(ctx, one.Cookie.Token, "weights_one", RatingWeights{}); err != nil || !reflect.DeepEqual(view.RatingWeights, defaults) {
		t.Fatalf("back to the defaults %+v: %v", view, err)
	}
}
