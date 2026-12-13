package accounts

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type ActivityVisitView struct {
	Username            string `json:"username"`
	Scope               string `json:"scope"`
	PreviousLastEventID string `json:"previous_last_event_id"`
	// Followed feed only: followed cinemas whose own page was visited past the
	// feed's previous visit, by theater ID. Their activity up to that ID was seen.
	PreviousTheaterLastEventIDs map[string]string `json:"previous_theater_last_event_ids,omitempty"`
}

func activityVisitInput(scope, rawID string) (int64, error) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	validScope := scope == "followed" || (strings.HasPrefix(scope, "theater:") && theaterPreferenceID.MatchString(strings.TrimPrefix(scope, "theater:")))
	if !validScope || err != nil || id < 0 || strconv.FormatInt(id, 10) != rawID {
		return 0, ErrInvalidInput
	}
	return id, nil
}

// VisitActivity atomically captures the previous visit and advances its watermark.
// The account lock serializes visits from different sessions/devices, including
// the first insert. Older pages/devices can never move the watermark backwards.
func (s *Service) VisitActivity(ctx context.Context, rawSession, expectedUsername, scope, lastEventID string) (ActivityVisitView, error) {
	return s.visitActivity(ctx, rawSession, expectedUsername, scope, lastEventID, false)
}

func (s *Service) MarkAllActivityConsulted(ctx context.Context, rawSession, expectedUsername, lastEventID string) (ActivityVisitView, error) {
	return s.visitActivity(ctx, rawSession, expectedUsername, "followed", lastEventID, true)
}

func (s *Service) visitActivity(ctx context.Context, rawSession, expectedUsername, scope, lastEventID string, explicit bool) (ActivityVisitView, error) {
	id, err := activityVisitInput(scope, lastEventID)
	if err != nil {
		return ActivityVisitView{}, err
	}
	var view ActivityVisitView
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		if *a.username != expectedUsername {
			return ErrUnauthorized
		}
		var previous int64
		err = tx.QueryRow(ctx, `SELECT last_event_id FROM account_activity_visits WHERE account_id=$1 AND scope=$2`, a.id, scope).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ErrUnavailable
		}
		view = ActivityVisitView{Username: *a.username, Scope: scope, PreviousLastEventID: strconv.FormatInt(previous, 10)}
		if scope == "followed" {
			reading, err := readActivityReading(ctx, tx, a)
			if err != nil {
				return err
			}
			if view.PreviousTheaterLastEventIDs, err = followedTheaterVisits(ctx, tx, a, previous); err != nil {
				return err
			}
			// Enforce manual mode on the server too: a stale automatic tab must
			// never clear activity after another device enables manual reading.
			if reading.ManualReading && !explicit {
				return nil
			}
			if _, err = tx.Exec(ctx, `DELETE FROM account_activity_reads WHERE account_id=$1 AND event_id<=$2`, a.id, id); err != nil {
				return ErrUnavailable
			}
		} else {
			// A followed cinema's page shares the followed feed's reading state:
			// activity seen in the feed is not new here, and visiting this page
			// marks its activity seen in the feed, in automatic mode only.
			theaterID := strings.TrimPrefix(scope, "theater:")
			var followed bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM account_theater_follows WHERE account_id=$1 AND $2=ANY(theater_ids))`, a.id, theaterID).Scan(&followed); err != nil {
				return ErrUnavailable
			}
			if followed {
				reading, err := readActivityReading(ctx, tx, a)
				if err != nil {
					return err
				}
				if last, _ := strconv.ParseInt(reading.LastReadEventID, 10, 64); last > previous {
					view.PreviousLastEventID = reading.LastReadEventID
				}
				if reading.ManualReading {
					return nil
				}
				if _, err = tx.Exec(ctx, `DELETE FROM account_activity_reads r USING cinema_activity_episodes e
				 WHERE r.account_id=$1 AND r.event_id<=$2 AND e.id=r.event_id AND e.theater_id=$3`, a.id, id, theaterID); err != nil {
					return ErrUnavailable
				}
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO account_activity_visits(account_id,scope,last_event_id) VALUES($1,$2,$3)
		 ON CONFLICT(account_id,scope) DO UPDATE SET last_event_id=greatest(account_activity_visits.last_event_id,excluded.last_event_id)`, a.id, scope, id)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return ActivityVisitView{}, err
	}
	return view, nil
}

// The caller holds the account lock. Lists followed cinemas whose page visit
// reaches past the followed feed's previous visit.
func followedTheaterVisits(ctx context.Context, tx pgx.Tx, a account, previous int64) (map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT t.id,v.last_event_id FROM account_theater_follows f CROSS JOIN unnest(f.theater_ids) t(id)
	 JOIN account_activity_visits v ON v.account_id=f.account_id AND v.scope='theater:'||t.id
	 WHERE f.account_id=$1 AND v.last_event_id>$2`, a.id, previous)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer rows.Close()
	var visits map[string]string
	for rows.Next() {
		var theaterID string
		var last int64
		if err := rows.Scan(&theaterID, &last); err != nil {
			return nil, ErrUnavailable
		}
		if visits == nil {
			visits = map[string]string{}
		}
		visits[theaterID] = strconv.FormatInt(last, 10)
	}
	if rows.Err() != nil {
		return nil, ErrUnavailable
	}
	return visits, nil
}
