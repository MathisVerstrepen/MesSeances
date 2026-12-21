package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/nonfilm"
)

// HideableNonFilmCategories lists, in display order, the page types an account
// can remove from its cinema programmes: the non-film categories, and each
// kind of special screening on its own.
func HideableNonFilmCategories() []string {
	return []string{string(nonfilm.CategoryActivity), string(nonfilm.CategoryTalk), string(nonfilm.CategoryStage),
		string(nonfilm.KindFilmLecture), string(nonfilm.KindSurprise)}
}

// DisplayPreferencesView tells which page types an account removes from its
// cinema programmes.
type DisplayPreferencesView struct {
	Username                string   `json:"username"`
	HiddenNonFilmCategories []string `json:"hidden_non_film_categories"`
}

// ValidHiddenNonFilmCategories accepts distinct hideable categories.
func ValidHiddenNonFilmCategories(values []string) bool {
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
	view := DisplayPreferencesView{Username: *a.username, HiddenNonFilmCategories: []string{}}
	var hidden []string
	err := tx.QueryRow(ctx, `SELECT hidden_non_film_categories FROM account_display_preferences WHERE account_id=$1`, a.id).Scan(&hidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return view, nil
	}
	if err != nil {
		return DisplayPreferencesView{}, ErrUnavailable
	}
	view.HiddenNonFilmCategories = canonicalNonFilmCategories(hidden)
	return view, nil
}

// DisplayPreferences reads the non-film sessions the account hides.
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

// SaveDisplayPreferences replaces the categories of non-film sessions the
// account hides.
func (s *Service) SaveDisplayPreferences(ctx context.Context, rawSession, expectedUsername string, hidden []string) (DisplayPreferencesView, error) {
	if !ValidHiddenNonFilmCategories(hidden) {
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
		if _, err := tx.Exec(ctx, `INSERT INTO account_display_preferences(account_id,hidden_non_film_categories,updated_at) VALUES($1,$2,$3)
 ON CONFLICT (account_id) DO UPDATE SET hidden_non_film_categories=EXCLUDED.hidden_non_film_categories,updated_at=EXCLUDED.updated_at`,
			a.id, canonicalNonFilmCategories(hidden), s.now().UTC()); err != nil {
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
