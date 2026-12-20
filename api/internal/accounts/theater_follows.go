package accounts

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
)

var ErrTheaterFollowsChanged = errors.New("account theater follows changed")

// TheaterFollowsView lists the followed cinemas: the selected cinemas whose
// activity is not hidden. Revision is the sum of the selection and hidden-list
// revisions, both monotonic, so it increases whenever either list changes.
type TheaterFollowsView struct {
	Username         string   `json:"username"`
	Revision         string   `json:"revision"`
	TheaterIDs       []string `json:"theater_ids"`
	HiddenTheaterIDs []string `json:"hidden_theater_ids"`
}

type theaterFollows struct {
	view           TheaterFollowsView
	revision       int64
	selected       []string
	hidden         []string
	hiddenRevision int64
}

func followsRevision(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || n > 2*maxTheaterPreferenceRevision || strconv.FormatInt(n, 10) != raw {
		return 0, ErrInvalidInput
	}
	return n, nil
}

// readTheaterFollows requires the authorized account lock, including for absent
// state. Absent rows read as revision 0 and empty lists without insertion.
func readTheaterFollows(ctx context.Context, tx pgx.Tx, a account) (theaterFollows, error) {
	var state theaterFollows
	var selectedRevision int64
	err := tx.QueryRow(ctx, `SELECT coalesce(p.revision,0),coalesce(p.theater_ids,'{}'::text[]),coalesce(h.revision,0),coalesce(h.theater_ids,'{}'::text[])
	 FROM (SELECT $1::bigint account_id) a
	 LEFT JOIN account_theater_preferences p ON p.account_id=a.account_id
	 LEFT JOIN account_activity_hidden_theaters h ON h.account_id=a.account_id`, a.id).Scan(&selectedRevision, &state.selected, &state.hiddenRevision, &state.hidden)
	if err != nil {
		return theaterFollows{}, ErrUnavailable
	}
	slices.Sort(state.selected)
	slices.Sort(state.hidden)
	state.revision = selectedRevision + state.hiddenRevision
	state.view = TheaterFollowsView{Username: *a.username, Revision: strconv.FormatInt(state.revision, 10), TheaterIDs: []string{}, HiddenTheaterIDs: []string{}}
	for _, id := range state.selected {
		if _, hidden := slices.BinarySearch(state.hidden, id); hidden {
			state.view.HiddenTheaterIDs = append(state.view.HiddenTheaterIDs, id)
		} else {
			state.view.TheaterIDs = append(state.view.TheaterIDs, id)
		}
	}
	return state, nil
}

func (state theaterFollows) followed(theaterID string) bool {
	_, found := slices.BinarySearch(state.view.TheaterIDs, theaterID)
	return found
}

func (s *Service) TheaterFollows(ctx context.Context, rawSession string) (TheaterFollowsView, error) {
	var view TheaterFollowsView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		state, err := readTheaterFollows(ctx, tx, a)
		view = state.view
		return err
	})
	if err != nil {
		return TheaterFollowsView{}, err
	}
	return view, nil
}

// SaveTheaterFollows shows (followed) or hides the activity of selected
// cinemas. Every cinema must be in the selection the client last saw.
func (s *Service) SaveTheaterFollows(ctx context.Context, rawSession, expectedUsername, expectedRevision string, theaterIDs []string, followed bool) (TheaterFollowsView, error) {
	revision, err := followsRevision(expectedRevision)
	if err != nil {
		return TheaterFollowsView{}, err
	}
	ids, err := canonicalTheaterIDs(theaterIDs)
	if err != nil || len(ids) == 0 {
		return TheaterFollowsView{}, ErrInvalidInput
	}
	var view TheaterFollowsView
	err = s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		if *a.username != expectedUsername {
			return ErrUnauthorized
		}
		state, err := readTheaterFollows(ctx, tx, a)
		if err != nil {
			return err
		}
		if state.revision != revision {
			return ErrTheaterFollowsChanged
		}
		for _, id := range ids {
			if _, selected := slices.BinarySearch(state.selected, id); !selected {
				return ErrInvalidInput
			}
		}
		hidden := slices.Clone(state.view.HiddenTheaterIDs)
		if followed {
			hidden = slices.DeleteFunc(hidden, func(id string) bool {
				_, found := slices.BinarySearch(ids, id)
				return found
			})
		} else {
			hidden = append(hidden, ids...)
			slices.Sort(hidden)
			hidden = slices.Compact(hidden)
		}
		if slices.Equal(hidden, state.hidden) {
			view = state.view
			return nil
		}
		if err := saveHiddenTheaters(ctx, tx, a, state.hiddenRevision, hidden); err != nil {
			return err
		}
		state, err = readTheaterFollows(ctx, tx, a)
		view = state.view
		return err
	})
	if err != nil {
		return TheaterFollowsView{}, err
	}
	return view, nil
}

func saveHiddenTheaters(ctx context.Context, tx pgx.Tx, a account, stored int64, ids []string) error {
	if stored == maxTheaterPreferenceRevision {
		return ErrUnavailable
	}
	if ids == nil {
		ids = []string{}
	}
	var err error
	if stored == 0 {
		_, err = tx.Exec(ctx, `INSERT INTO account_activity_hidden_theaters(account_id,revision,theater_ids) VALUES($1,1,$2)`, a.id, ids)
	} else {
		_, err = tx.Exec(ctx, `UPDATE account_activity_hidden_theaters SET revision=$2,theater_ids=$3 WHERE account_id=$1`, a.id, stored+1, ids)
	}
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

// pruneHiddenTheaters drops deselected cinemas from the hidden list, so that a
// cinema selected again is followed again. The caller holds the account lock.
func pruneHiddenTheaters(ctx context.Context, tx pgx.Tx, a account, selected []string) error {
	var stored int64
	var hidden []string
	err := tx.QueryRow(ctx, `SELECT revision,theater_ids FROM account_activity_hidden_theaters WHERE account_id=$1`, a.id).Scan(&stored, &hidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return ErrUnavailable
	}
	kept := slices.DeleteFunc(slices.Clone(hidden), func(id string) bool {
		_, found := slices.BinarySearch(selected, id)
		return !found
	})
	if len(kept) == len(hidden) {
		return nil
	}
	slices.Sort(kept)
	return saveHiddenTheaters(ctx, tx, a, stored, kept)
}
