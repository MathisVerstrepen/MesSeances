package accounts

import (
	"errors"
	"slices"
	"testing"
)

func TestDisplayPreferencesIntegration(t *testing.T) {
	f := newLifecycleFixture(t)
	ctx := t.Context()
	one := f.complete(t, "one@example.com", "display_one")
	two := f.complete(t, "two@example.com", "display_two")

	view, err := f.service.DisplayPreferences(ctx, one.Cookie.Token)
	if err != nil || view.Username != "display_one" || view.HiddenNonFilmCategories == nil || len(view.HiddenNonFilmCategories) != 0 {
		t.Fatalf("default view %+v: %v", view, err)
	}
	for _, invalid := range [][]string{{"hidden"}, {"screening"}, {"activity", "activity"}, {""}} {
		if _, err := f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", invalid); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%v accepted: %v", invalid, err)
		}
	}
	if _, err := f.service.SaveDisplayPreferences(ctx, two.Cookie.Token, "display_one", []string{"activity"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner", err)
	}
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", []string{"activity"}); err != nil || !slices.Equal(view.HiddenNonFilmCategories, []string{"activity"}) {
		t.Fatalf("hide activities %+v: %v", view, err)
	}
	if view, err = f.service.DisplayPreferences(ctx, one.Cookie.Token); err != nil || !slices.Equal(view.HiddenNonFilmCategories, []string{"activity"}) {
		t.Fatalf("read back %+v: %v", view, err)
	}
	if other, err := f.service.DisplayPreferences(ctx, two.Cookie.Token); err != nil || len(other.HiddenNonFilmCategories) != 0 {
		t.Fatal("preference leaked across accounts", other, err)
	}
	all := HideableNonFilmCategories()
	reversed := slices.Clone(all)
	slices.Reverse(reversed)
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", reversed); err != nil || !slices.Equal(view.HiddenNonFilmCategories, all) {
		t.Fatalf("hide every type %+v: %v", view, err)
	}
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", []string{}); err != nil || len(view.HiddenNonFilmCategories) != 0 {
		t.Fatalf("show activities again %+v: %v", view, err)
	}
}
