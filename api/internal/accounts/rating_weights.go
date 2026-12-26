package accounts

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/ratings"
)

// RatingWeights tells which ratings count differently in the average the
// account sees on film pages. The others count once.
type RatingWeights struct {
	Ignored []string `json:"ignored"`
	Half    []string `json:"half"`
	Double  []string `json:"double"`
}

// RatingWeightsView is the choice of one account.
type RatingWeightsView struct {
	Username string `json:"username"`
	RatingWeights
}

// Valid accepts known ratings, each listed at most once, one of them at least
// being kept.
func (w RatingWeights) Valid() bool {
	seen := map[string]bool{}
	for _, key := range slices.Concat(w.Ignored, w.Half, w.Double) {
		if seen[key] || !slices.Contains(ratings.Keys(), key) {
			return false
		}
		seen[key] = true
	}
	return len(w.Ignored) < len(ratings.Keys())
}

func readRatingWeights(ctx context.Context, tx pgx.Tx, a account) (RatingWeightsView, error) {
	view := RatingWeightsView{Username: *a.username, RatingWeights: RatingWeights{Ignored: []string{}, Half: []string{}, Double: []string{}}}
	rows, err := tx.Query(ctx, `SELECT rating,weight FROM account_rating_weights WHERE account_id=$1`, a.id)
	if err != nil {
		return RatingWeightsView{}, ErrUnavailable
	}
	stored := map[string]string{}
	var rating, weight string
	if _, err := pgx.ForEachRow(rows, []any{&rating, &weight}, func() error {
		stored[rating] = weight
		return nil
	}); err != nil {
		return RatingWeightsView{}, ErrUnavailable
	}
	for _, key := range ratings.Keys() {
		switch stored[key] {
		case "ignored":
			view.Ignored = append(view.Ignored, key)
		case "half":
			view.Half = append(view.Half, key)
		case "double":
			view.Double = append(view.Double, key)
		}
	}
	return view, nil
}

// RatingWeights reads the weights of the account.
func (s *Service) RatingWeights(ctx context.Context, rawSession string) (RatingWeightsView, error) {
	var view RatingWeightsView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		view, err = readRatingWeights(ctx, tx, a)
		return err
	})
	if err != nil {
		return RatingWeightsView{}, err
	}
	return view, nil
}

// SaveRatingWeights replaces the weights of the account.
func (s *Service) SaveRatingWeights(ctx context.Context, rawSession, expectedUsername string, weights RatingWeights) (RatingWeightsView, error) {
	if !weights.Valid() {
		return RatingWeightsView{}, ErrInvalidInput
	}
	var view RatingWeightsView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		if *a.username != expectedUsername {
			return ErrUnauthorized
		}
		if _, err := tx.Exec(ctx, `DELETE FROM account_rating_weights WHERE account_id=$1`, a.id); err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `INSERT INTO account_rating_weights(account_id,rating,weight,updated_at)
SELECT $1::bigint,rating,'ignored',$5::timestamptz FROM unnest($2::text[]) rating UNION ALL
SELECT $1::bigint,rating,'half',$5::timestamptz FROM unnest($3::text[]) rating UNION ALL
SELECT $1::bigint,rating,'double',$5::timestamptz FROM unnest($4::text[]) rating`,
			a.id, weights.Ignored, weights.Half, weights.Double, s.now().UTC()); err != nil {
			return ErrUnavailable
		}
		view, err = readRatingWeights(ctx, tx, a)
		return err
	})
	if err != nil {
		return RatingWeightsView{}, err
	}
	return view, nil
}
