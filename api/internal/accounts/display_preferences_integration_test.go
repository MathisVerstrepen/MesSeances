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
	if err != nil || view.Username != "display_one" || view.HiddenNonFilmCategories == nil || len(view.HiddenNonFilmCategories) != 0 ||
		!slices.Equal(view.ReducedNonFilmCategories, []string{"activity"}) {
		t.Fatalf("default view %+v: %v", view, err)
	}
	for _, invalid := range [][]string{{"hidden"}, {"screening"}, {"activity", "activity"}, {""}} {
		if _, err := f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", invalid, nil); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("hidden %v accepted: %v", invalid, err)
		}
		if _, err := f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", nil, invalid); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("reduced %v accepted: %v", invalid, err)
		}
	}
	if _, err := f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", []string{"activity"}, []string{"activity"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("a type both hidden and reduced was accepted", err)
	}
	if _, err := f.service.SaveDisplayPreferences(ctx, two.Cookie.Token, "display_one", []string{"activity"}, nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("client chose owner", err)
	}
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", []string{"activity"}, []string{"surprise", "talk"}); err != nil ||
		!slices.Equal(view.HiddenNonFilmCategories, []string{"activity"}) || !slices.Equal(view.ReducedNonFilmCategories, []string{"talk", "surprise"}) {
		t.Fatalf("hide activities %+v: %v", view, err)
	}
	if view, err = f.service.DisplayPreferences(ctx, one.Cookie.Token); err != nil ||
		!slices.Equal(view.HiddenNonFilmCategories, []string{"activity"}) || !slices.Equal(view.ReducedNonFilmCategories, []string{"talk", "surprise"}) {
		t.Fatalf("read back %+v: %v", view, err)
	}
	if other, err := f.service.DisplayPreferences(ctx, two.Cookie.Token); err != nil || len(other.HiddenNonFilmCategories) != 0 || !slices.Equal(other.ReducedNonFilmCategories, []string{"activity"}) {
		t.Fatal("preference leaked across accounts", other, err)
	}
	all := HideableNonFilmCategories()
	reversed := slices.Clone(all)
	slices.Reverse(reversed)
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", reversed, nil); err != nil || !slices.Equal(view.HiddenNonFilmCategories, all) || len(view.ReducedNonFilmCategories) != 0 {
		t.Fatalf("hide every type %+v: %v", view, err)
	}
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", nil, reversed); err != nil || !slices.Equal(view.ReducedNonFilmCategories, all) || len(view.HiddenNonFilmCategories) != 0 {
		t.Fatalf("reduce every type %+v: %v", view, err)
	}
	if view, err = f.service.SaveDisplayPreferences(ctx, one.Cookie.Token, "display_one", []string{}, []string{}); err != nil || len(view.HiddenNonFilmCategories) != 0 || len(view.ReducedNonFilmCategories) != 0 {
		t.Fatalf("show every type again %+v: %v", view, err)
	}
	// Showing everything is a choice: the defaults do not come back.
	if view, err = f.service.DisplayPreferences(ctx, one.Cookie.Token); err != nil || view.ReducedNonFilmCategories == nil || len(view.ReducedNonFilmCategories) != 0 {
		t.Fatalf("read back every type shown %+v: %v", view, err)
	}
}
