package accounts

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	NotificationKindActivity  = "cinema_activity"
	NotificationKindWatchlist = "watchlist_screening"
	NotificationKindDirector  = "director_screening"
	// Planning alerts follow the account's personal planning rather than the
	// cinema activity journal, and have no cinema scope.
	NotificationKindPlanningReminder = "planning_reminder"
	NotificationKindPlanningChange   = "planning_change"
	NotificationKindPlanningSummary  = "planning_summary"

	NotificationScopeFollowed  = "followed"
	NotificationScopePreferred = "preferred"
	NotificationScopeCustom    = "custom"
	NotificationScopeNone      = "none"

	maxNotificationRules          = 20
	maxDirectorNotificationRules  = 50
	maxNotificationCustomTheaters = 64
	maxDirectorNameLength         = 256
)

var (
	ErrNotificationRuleNotFound = errors.New("notification rule not found")
	ErrNotificationRuleLimit    = errors.New("notification rule limit reached")
	ErrNotificationRuleExists   = errors.New("notification rule already exists")
)

// planningReminderLeads are the delays a reminder can be sent before a
// planned showtime, in minutes.
var planningReminderLeads = []int{15, 30, 60, 120, 180, 1440}

// PlanningNotificationKind reports the kinds driven by the personal planning.
func PlanningNotificationKind(kind string) bool {
	return kind == NotificationKindPlanningReminder || kind == NotificationKindPlanningChange || kind == NotificationKindPlanningSummary
}

// NotificationRuleInput is a complete rule definition. Kind is immutable after
// creation; changing the cinema scope or re-enabling re-arms the rule so that
// previously published activity never notifies retroactively.
type NotificationRuleInput struct {
	Kind           string
	TheaterScope   string
	TheaterIDs     []string
	IncludeReturns bool
	Enabled        bool
	Push           bool
	Email          bool
	// DirectorID and DirectorName identify the TMDB person of a director
	// alert; both are empty for other kinds. The director is immutable.
	DirectorID   int64
	DirectorName string
	// LeadMinutes is how long before a planned showtime a reminder is sent;
	// zero for other kinds.
	LeadMinutes int
}

// NotificationDirector is the TMDB person a director alert follows.
type NotificationDirector struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type NotificationRuleView struct {
	ID             string                `json:"id"`
	Kind           string                `json:"kind"`
	TheaterScope   string                `json:"theater_scope"`
	TheaterIDs     []string              `json:"theater_ids"`
	IncludeReturns bool                  `json:"include_returns"`
	Enabled        bool                  `json:"enabled"`
	Push           bool                  `json:"push"`
	Email          bool                  `json:"email"`
	Director       *NotificationDirector `json:"director"`
	LeadMinutes    *int                  `json:"lead_minutes"`
	CreatedAt      time.Time             `json:"created_at"`
}

type NotificationRulesView struct {
	Username          string                 `json:"username"`
	Rules             []NotificationRuleView `json:"rules"`
	MaxRules          int                    `json:"max_rules"`
	MaxDirectorRules  int                    `json:"max_director_rules"`
	MaxCustomTheaters int                    `json:"max_custom_theaters"`
	ReminderLeads     []int                  `json:"reminder_leads"`
}

// normalizeDirectorName collapses whitespace and rejects control characters.
func normalizeDirectorName(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ErrInvalidInput
	}
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || len(name) > maxDirectorNameLength || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidInput
	}
	return name, nil
}

func normalizeNotificationRule(in NotificationRuleInput) (NotificationRuleInput, error) {
	if PlanningNotificationKind(in.Kind) {
		if in.TheaterScope != NotificationScopeNone || len(in.TheaterIDs) != 0 || in.IncludeReturns || in.DirectorID != 0 || in.DirectorName != "" {
			return in, ErrInvalidInput
		}
		if (in.Kind == NotificationKindPlanningReminder) != slices.Contains(planningReminderLeads, in.LeadMinutes) || in.Kind != NotificationKindPlanningReminder && in.LeadMinutes != 0 {
			return in, ErrInvalidInput
		}
		in.TheaterIDs = []string{}
		return in, nil
	}
	if in.LeadMinutes != 0 {
		return in, ErrInvalidInput
	}
	switch in.Kind {
	case NotificationKindActivity, NotificationKindWatchlist:
		if in.Kind == NotificationKindWatchlist && in.IncludeReturns || in.DirectorID != 0 || in.DirectorName != "" {
			return in, ErrInvalidInput
		}
	case NotificationKindDirector:
		if in.IncludeReturns || in.DirectorID <= 0 {
			return in, ErrInvalidInput
		}
		name, err := normalizeDirectorName(in.DirectorName)
		if err != nil {
			return in, err
		}
		in.DirectorName = name
	default:
		return in, ErrInvalidInput
	}
	switch in.TheaterScope {
	case NotificationScopeFollowed, NotificationScopePreferred:
		if len(in.TheaterIDs) != 0 {
			return in, ErrInvalidInput
		}
		in.TheaterIDs = []string{}
	case NotificationScopeCustom:
		if len(in.TheaterIDs) == 0 || len(in.TheaterIDs) > maxNotificationCustomTheaters {
			return in, ErrInvalidInput
		}
		ids, err := canonicalTheaterIDs(in.TheaterIDs)
		if err != nil {
			return in, err
		}
		in.TheaterIDs = ids
	default:
		return in, ErrInvalidInput
	}
	return in, nil
}

func parseNotificationID(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != raw {
		return 0, ErrInvalidInput
	}
	return n, nil
}

// readNotificationRules requires the authorized account lock.
func readNotificationRules(ctx context.Context, tx pgx.Tx, a account) (NotificationRulesView, error) {
	view := NotificationRulesView{Username: *a.username, Rules: []NotificationRuleView{}, MaxRules: maxNotificationRules, MaxDirectorRules: maxDirectorNotificationRules, MaxCustomTheaters: maxNotificationCustomTheaters, ReminderLeads: planningReminderLeads}
	rows, err := tx.Query(ctx, `SELECT id,kind,theater_scope,theater_ids,include_returns,enabled,push,email,created_at,director_id,director_name,lead_minutes FROM account_notification_rules WHERE account_id=$1 ORDER BY id`, a.id)
	if err != nil {
		return view, ErrUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var rule NotificationRuleView
		var id int64
		var directorID *int64
		var directorName *string
		if err := rows.Scan(&id, &rule.Kind, &rule.TheaterScope, &rule.TheaterIDs, &rule.IncludeReturns, &rule.Enabled, &rule.Push, &rule.Email, &rule.CreatedAt, &directorID, &directorName, &rule.LeadMinutes); err != nil {
			return view, ErrUnavailable
		}
		if directorID != nil && directorName != nil {
			rule.Director = &NotificationDirector{ID: strconv.FormatInt(*directorID, 10), Name: *directorName}
		}
		rule.ID, rule.CreatedAt = strconv.FormatInt(id, 10), rule.CreatedAt.UTC()
		slices.Sort(rule.TheaterIDs)
		view.Rules = append(view.Rules, rule)
	}
	if rows.Err() != nil {
		return view, ErrUnavailable
	}
	return view, nil
}

// notificationArmPosition is the newest committed journal event. Rules only
// match strictly newer events, so creating or widening a rule is silent.
func notificationArmPosition(ctx context.Context, tx pgx.Tx) (int64, error) {
	var id int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(id),0) FROM cinema_activity_episodes`).Scan(&id); err != nil {
		return 0, ErrUnavailable
	}
	return id, nil
}

func (s *Service) NotificationRules(ctx context.Context, rawSession string) (NotificationRulesView, error) {
	var view NotificationRulesView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		view, err = readNotificationRules(ctx, tx, a)
		return err
	})
	if err != nil {
		return NotificationRulesView{}, err
	}
	return view, nil
}

func (s *Service) notificationRuleMutation(ctx context.Context, rawSession, expectedUsername string, mutate func(pgx.Tx, account) error) (NotificationRulesView, error) {
	var view NotificationRulesView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		if *a.username != expectedUsername {
			return ErrUnauthorized
		}
		if err := mutate(tx, a); err != nil {
			return err
		}
		view, err = readNotificationRules(ctx, tx, a)
		return err
	})
	if err != nil {
		return NotificationRulesView{}, err
	}
	return view, nil
}

func (s *Service) CreateNotificationRule(ctx context.Context, rawSession, expectedUsername string, input NotificationRuleInput) (NotificationRulesView, error) {
	input, err := normalizeNotificationRule(input)
	if err != nil {
		return NotificationRulesView{}, err
	}
	return s.notificationRuleMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		// Director alerts have their own, larger budget: each one notifies at
		// most once per film.
		var count, same int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE (kind='director_screening')=$2), count(*) FILTER (WHERE kind='director_screening' AND director_id=$3)
 FROM account_notification_rules WHERE account_id=$1`, a.id, input.Kind == NotificationKindDirector, input.DirectorID).Scan(&count, &same); err != nil {
			return ErrUnavailable
		}
		if input.Kind == NotificationKindDirector && same > 0 {
			return ErrNotificationRuleExists
		}
		if err := planningRuleUnique(ctx, tx, a.id, 0, input); err != nil {
			return err
		}
		if input.Kind == NotificationKindDirector && count >= maxDirectorNotificationRules || input.Kind != NotificationKindDirector && count >= maxNotificationRules {
			return ErrNotificationRuleLimit
		}
		armed, err := notificationArmPosition(ctx, tx)
		if err != nil {
			return err
		}
		now := s.now().UTC()
		var directorID, directorName, leadMinutes any
		if input.Kind == NotificationKindDirector {
			directorID, directorName = input.DirectorID, input.DirectorName
		}
		if input.Kind == NotificationKindPlanningReminder {
			leadMinutes = input.LeadMinutes
		}
		_, err = tx.Exec(ctx, `INSERT INTO account_notification_rules(account_id,kind,theater_scope,theater_ids,include_returns,enabled,push,email,armed_after_event_id,created_at,updated_at,director_id,director_name,lead_minutes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,$11,$12,$13)`,
			a.id, input.Kind, input.TheaterScope, input.TheaterIDs, input.IncludeReturns, input.Enabled, input.Push, input.Email, armed, now, directorID, directorName, leadMinutes)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

func (s *Service) UpdateNotificationRule(ctx context.Context, rawSession, expectedUsername, rawID string, input NotificationRuleInput) (NotificationRulesView, error) {
	id, err := parseNotificationID(rawID)
	if err != nil {
		return NotificationRulesView{}, err
	}
	input, err = normalizeNotificationRule(input)
	if err != nil {
		return NotificationRulesView{}, err
	}
	return s.notificationRuleMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		var kind, scope string
		var ids []string
		var includeReturns, enabled, push, email bool
		var directorID int64
		var leadMinutes int
		err := tx.QueryRow(ctx, `SELECT kind,theater_scope,theater_ids,include_returns,enabled,push,email,coalesce(director_id,0),coalesce(lead_minutes,0) FROM account_notification_rules WHERE account_id=$1 AND id=$2 FOR UPDATE`, a.id, id).Scan(&kind, &scope, &ids, &includeReturns, &enabled, &push, &email, &directorID, &leadMinutes)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotificationRuleNotFound
		}
		if err != nil {
			return ErrUnavailable
		}
		if kind != input.Kind || directorID != input.DirectorID {
			return ErrInvalidInput
		}
		slices.Sort(ids)
		if scope == input.TheaterScope && slices.Equal(ids, input.TheaterIDs) && includeReturns == input.IncludeReturns && enabled == input.Enabled && push == input.Push && email == input.Email && leadMinutes == input.LeadMinutes {
			return nil
		}
		if leadMinutes != input.LeadMinutes {
			if err := planningRuleUnique(ctx, tx, a.id, id, input); err != nil {
				return err
			}
		}
		// Re-arm only when the matched population can grow; disabling, narrowing
		// return inclusion or an unchanged scope keeps the existing position.
		rearm := scope != input.TheaterScope || !slices.Equal(ids, input.TheaterIDs) || (!enabled && input.Enabled) || (!includeReturns && input.IncludeReturns)
		armed := int64(-1)
		if rearm {
			if armed, err = notificationArmPosition(ctx, tx); err != nil {
				return err
			}
		}
		var lead any
		if input.Kind == NotificationKindPlanningReminder {
			lead = input.LeadMinutes
		}
		_, err = tx.Exec(ctx, `UPDATE account_notification_rules SET theater_scope=$3,theater_ids=$4,include_returns=$5,enabled=$6,push=$9,email=$10,lead_minutes=$11,
 armed_after_event_id=CASE WHEN $7::bigint<0 THEN armed_after_event_id ELSE greatest(armed_after_event_id,$7) END,
 updated_at=greatest(created_at,$8) WHERE account_id=$1 AND id=$2`, a.id, id, input.TheaterScope, input.TheaterIDs, input.IncludeReturns, input.Enabled, armed, s.now().UTC(), input.Push, input.Email, lead)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

// planningRuleUnique allows one change alert, one summary and one reminder per
// delay; except names the rule being updated.
func planningRuleUnique(ctx context.Context, tx pgx.Tx, accountID, except int64, input NotificationRuleInput) error {
	if !PlanningNotificationKind(input.Kind) {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM account_notification_rules WHERE account_id=$1 AND id<>$2 AND kind=$3 AND coalesce(lead_minutes,0)=$4)`,
		accountID, except, input.Kind, input.LeadMinutes).Scan(&exists); err != nil {
		return ErrUnavailable
	}
	if exists {
		return ErrNotificationRuleExists
	}
	return nil
}

// DeleteNotificationRule keeps delivered inbox entries; their rule reference is
// cleared by the foreign key.
func (s *Service) DeleteNotificationRule(ctx context.Context, rawSession, expectedUsername, rawID string) (NotificationRulesView, error) {
	id, err := parseNotificationID(rawID)
	if err != nil {
		return NotificationRulesView{}, err
	}
	return s.notificationRuleMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		tag, err := tx.Exec(ctx, `DELETE FROM account_notification_rules WHERE account_id=$1 AND id=$2`, a.id, id)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() == 0 {
			return ErrNotificationRuleNotFound
		}
		return nil
	})
}
