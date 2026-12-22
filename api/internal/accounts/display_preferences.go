package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/nonfilm"
	"messeances/api/internal/schedule"
)

// HideableNonFilmCategories lists, in display order, the page types an account
// can hide or reduce: the non-film categories, and each kind of special
// screening on its own.
func HideableNonFilmCategories() []string {
	return []string{string(nonfilm.CategoryActivity), string(nonfilm.CategoryTalk), string(nonfilm.CategoryStage),
		string(nonfilm.KindFilmLecture), string(nonfilm.KindSurprise)}
}

// defaultReducedNonFilmCategories lists the page types reduced until the
// account chooses. The website applies the same default to visitors without an
// account (defaultReducedTypes in web/app/utils/nonFilm.ts).
func defaultReducedNonFilmCategories() []string {
	return []string{string(nonfilm.CategoryActivity)}
}

// DisplayPreferencesView tells which page types an account removes from its
// views: hidden ones everywhere, reduced ones everywhere but on each cinema's
// own page. The types in neither list are shown.
type DisplayPreferencesView struct {
	Username                 string   `json:"username"`
	HiddenNonFilmCategories  []string `json:"hidden_non_film_categories"`
	ReducedNonFilmCategories []string `json:"reduced_non_film_categories"`
}

// ValidDisplayPreferences accepts hideable categories, each listed at most
// once across both lists.
func ValidDisplayPreferences(hidden, reduced []string) bool {
	values := slices.Concat(hidden, reduced)
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if seen[value] || !slices.Contains(HideableNonFilmCategories(), value) {
			return false
		}
		seen[value] = true
	}
	return true
}

// canonicalNonFilmCategories orders categories like HideableNonFilmCategories.
func canonicalNonFilmCategories(values []string) []string {
	result := []string{}
	for _, category := range HideableNonFilmCategories() {
		if slices.Contains(values, category) {
			result = append(result, category)
		}
	}
	return result
}

func readDisplayPreferences(ctx context.Context, tx pgx.Tx, a account) (DisplayPreferencesView, error) {
	var hidden []string
	reduced := defaultReducedNonFilmCategories()
	err := tx.QueryRow(ctx, `SELECT hidden_non_film_categories,reduced_non_film_categories FROM account_display_preferences WHERE account_id=$1`, a.id).Scan(&hidden, &reduced)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DisplayPreferencesView{}, ErrUnavailable
	}
	return DisplayPreferencesView{
		Username:                 *a.username,
		HiddenNonFilmCategories:  canonicalNonFilmCategories(hidden),
		ReducedNonFilmCategories: canonicalNonFilmCategories(reduced),
	}, nil
}

// readActivityExclusions lists the special screenings absent from the account's
// followed activity and its alerts: hidden or reduced, since neither is a
// cinema's own page. Other page types never enter cinema activity.
func readActivityExclusions(ctx context.Context, tx pgx.Tx, a account) ([]string, error) {
	view, err := readDisplayPreferences(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	excluded := []string{}
	for _, value := range slices.Concat(view.HiddenNonFilmCategories, view.ReducedNonFilmCategories) {
		if schedule.ValidExcludedScreenings([]string{value}) {
			excluded = append(excluded, value)
		}
	}
	return excluded, nil
}

// DisplayPreferences reads the page types the account hides or reduces, or the
// defaults until it chooses.
func (s *Service) DisplayPreferences(ctx context.Context, rawSession string) (DisplayPreferencesView, error) {
	var view DisplayPreferencesView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		view, err = readDisplayPreferences(ctx, tx, a)
		return err
	})
	if err != nil {
		return DisplayPreferencesView{}, err
	}
	return view, nil
}

// SaveDisplayPreferences replaces the page types the account hides and reduces.
func (s *Service) SaveDisplayPreferences(ctx context.Context, rawSession, expectedUsername string, hidden, reduced []string) (DisplayPreferencesView, error) {
	if !ValidDisplayPreferences(hidden, reduced) {
		return DisplayPreferencesView{}, ErrInvalidInput
	}
	var view DisplayPreferencesView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		if *a.username != expectedUsername {
			return ErrUnauthorized
		}
		if _, err := tx.Exec(ctx, `INSERT INTO account_display_preferences(account_id,hidden_non_film_categories,reduced_non_film_categories,updated_at) VALUES($1,$2,$3,$4)
 ON CONFLICT (account_id) DO UPDATE SET hidden_non_film_categories=EXCLUDED.hidden_non_film_categories,
  reduced_non_film_categories=EXCLUDED.reduced_non_film_categories,updated_at=EXCLUDED.updated_at`,
			a.id, canonicalNonFilmCategories(hidden), canonicalNonFilmCategories(reduced), s.now().UTC()); err != nil {
			return ErrUnavailable
		}
		view, err = readDisplayPreferences(ctx, tx, a)
		return err
	})
	if err != nil {
		return DisplayPreferencesView{}, err
	}
	return view, nil
}
