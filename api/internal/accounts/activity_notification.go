package accounts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

type ActivityNotificationView struct {
	Username        string `json:"username"`
	FollowsRevision string `json:"follows_revision"`
	HasNewActivity  bool   `json:"has_new_activity"`
}

// ActivityNotification reads the followed feed without advancing its visit.
func (s *Service) ActivityNotification(ctx context.Context, rawSession string) (ActivityNotificationView, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case s.followedActivityGate <- struct{}{}:
		defer func() { <-s.followedActivityGate }()
	default:
		return ActivityNotificationView{}, ErrUnavailable
	}
	var view ActivityNotificationView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout='2s'`); err != nil {
			return ErrUnavailable
		}
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		state, err := readTheaterFollows(ctx, tx, a)
		if err != nil {
			return err
		}
		follows := state.view
		view.Username, view.FollowsRevision = follows.Username, follows.Revision
		if len(follows.TheaterIDs) == 0 {
			return nil
		}
		excluded, err := readActivityExclusions(ctx, tx, a)
		if err != nil {
			return err
		}
		// Match identities visible in the followed feed. Baselines, superseded
		// episodes, non-film sessions, special screenings the account hides or
		// reduces and activity in unfollowed cinemas never notify. A visit of a
		// followed cinema's page consults its activity like a feed visit.
		err = tx.QueryRow(ctx, `SELECT EXISTS (
		 SELECT 1 FROM unnest($1::text[]) f(theater_id)
		 LEFT JOIN account_activity_visits tv ON tv.account_id=$2 AND tv.scope='theater:'||f.theater_id
		 JOIN cinema_activity_episodes e ON e.theater_id=f.theater_id
		 JOIN public_movie_sources s ON (s.source_provider,s.source_movie_id)=(e.anchor_provider,e.anchor_source_movie_id)
		 JOIN public_movies p ON p.id=s.public_movie_id
		 JOIN public_movies c ON c.id=coalesce(p.redirect_to_id,p.id) AND c.redirect_to_id IS NULL`+schedule.NonFilmOverrideJoinSQL+`
		 WHERE e.superseded_by_id IS NULL AND e.kind<>'baseline' AND `+schedule.FilmPageSQL+` AND NOT `+schedule.SpecialScreeningSQL+`=ANY($3::text[])
		 AND NOT coalesce((SELECT consulted FROM account_activity_reads WHERE account_id=$2 AND event_id=e.id),
		 e.id<=greatest(coalesce((SELECT last_event_id FROM account_activity_visits WHERE account_id=$2 AND scope='followed'),0),coalesce(tv.last_event_id,0)))
		)`, follows.TheaterIDs, a.id, excluded).Scan(&view.HasNewActivity)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return ActivityNotificationView{}, err
	}
	return view, nil
}
