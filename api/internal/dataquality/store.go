package dataquality

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// A dismissal without an end is forgotten once its problem has been gone for
	// this long: small cinemas go back and forth around a threshold from one week
	// to the next.
	dismissalMemory = 14 * 24 * time.Hour
	// Closed alerts are kept this long.
	closedRetention = 180 * 24 * time.Hour
	// An alert is only worth a message once a later evaluation confirms it: about
	// a quarter of those of a Wednesday are programmes published a few hours late.
	confirmation = 6 * time.Hour
	// Older alerts are not news any more, for a webhook configured later. It
	// exceeds the days a programme can stay undetermined.
	notificationWindow = 7 * 24 * time.Hour
)

// ErrAlertNotFound tells that an alert is closed or has no dismissal.
var ErrAlertNotFound = errors.New("data quality alert not found")

// activeDismissalSQL joins the dismissal d that hides alert a on day $1.
const activeDismissalSQL = `data_quality_dismissals d ON d.topic=a.topic AND d.theater_id=a.theater_id AND (d.until IS NULL OR d.until>=$1::date)`

// Store keeps the alerts, their dismissals and the last evaluation.
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Result describes one evaluation.
type Result struct {
	// Evaluated is false without a programme, or after a more recent evaluation.
	Evaluated             bool
	Open, Opened, Closed  int
	Cinemas, Undetermined int
	Version               int64
}

// Evaluate applies every check to the published programme and updates the
// alerts. Only its last step writes, to its own tables.
func (s *Store) Evaluate(ctx context.Context, now time.Time) (Result, error) {
	started := time.Now()
	cinemas, version, err := s.loadCinemas(ctx, now)
	if err != nil {
		return Result{}, err
	}
	if version == 0 {
		return Result{}, nil
	}
	return s.save(ctx, evaluate(cinemas, now), len(cinemas), version, now, started)
}

type openAlert struct {
	id                    int64
	check, topic, theater string
}

type alertKey struct{ check, theater string }

func (s *Store) save(ctx context.Context, found []evaluated, cinemas int, version int64, now, started time.Time) (Result, error) {
	failed := errors.New("save data quality alerts failed")
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Result{}, failed
	}
	defer rollback(tx)
	// The state row makes evaluations of two replicas take turns.
	var last *time.Time
	var known []string
	if err := tx.QueryRow(ctx, `SELECT evaluated_at,known_checks FROM data_quality_state WHERE singleton FOR UPDATE`).Scan(&last, &known); err != nil {
		return Result{}, failed
	}
	if last != nil && !now.After(*last) {
		return Result{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id,check_key,topic,theater_id FROM data_quality_alerts WHERE closed_at IS NULL`)
	if err != nil {
		return Result{}, failed
	}
	open := map[alertKey]openAlert{}
	worst := map[alertKey]int{}
	var alert openAlert
	if _, err := pgx.ForEachRow(rows, []any{&alert.id, &alert.check, &alert.topic, &alert.theater}, func() error {
		open[alertKey{alert.check, alert.theater}] = alert
		worst[alertKey{alert.topic, alert.theater}] = rank(alert.check)
		return nil
	}); err != nil {
		return Result{}, failed
	}

	result := Result{Evaluated: true, Cinemas: cinemas, Version: version}
	batch := &pgx.Batch{}
	kept := map[alertKey]bool{}
	undetermined, incompleteTopics := map[alertKey]bool{}, map[string]bool{}
	for _, item := range found {
		key := alertKey{item.check.Key, item.cinema.ID}
		if item.Undetermined {
			result.Undetermined++
			undetermined[alertKey{item.check.Topic, item.cinema.ID}] = true
			incompleteTopics[item.check.Topic] = true
			continue
		}
		result.Open++
		kept[key] = true
		if current, exists := open[key]; exists {
			batch.Queue(`UPDATE data_quality_alerts SET theater_name=$2,city=$3,message=$4,weight=$5,last_detected_at=$6 WHERE id=$1`,
				current.id, item.cinema.Name, item.cinema.City, item.Message, item.Weight, now)
			continue
		}
		result.Opened++
		// A cinema that was worse is no news.
		previous, had := worst[alertKey{item.check.Topic, item.cinema.ID}]
		notify := item.check.Notify && slices.Contains(known, item.check.Key) && (!had || rank(item.check.Key) < previous)
		batch.Queue(`INSERT INTO data_quality_alerts (check_key,topic,theater_id,provider,theater_name,city,message,weight,first_detected_at,last_detected_at,notify)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9,$10)`,
			item.check.Key, item.check.Topic, item.cinema.ID, item.cinema.Provider, item.cinema.Name, item.cinema.City, item.Message, item.Weight, now, notify)
	}
	for key, alert := range open {
		if kept[key] {
			continue
		}
		if undetermined[alertKey{alert.topic, alert.theater}] {
			result.Open++
			continue
		}
		result.Closed++
		batch.Queue(`UPDATE data_quality_alerts SET closed_at=$2 WHERE id=$1`, alert.id, now)
	}
	// What a check could not judge yet was there before it: the check stays
	// silent until an evaluation has covered every cinema.
	for _, check := range checks {
		if !incompleteTopics[check.Topic] && !slices.Contains(known, check.Key) {
			known = append(known, check.Key)
		}
	}
	today := now.In(paris).Format(time.DateOnly)
	batch.Queue(`DELETE FROM data_quality_dismissals d WHERE d.until<$1::date OR d.until IS NULL AND NOT EXISTS (
	SELECT 1 FROM data_quality_alerts a WHERE a.topic=d.topic AND a.theater_id=d.theater_id AND (a.closed_at IS NULL OR a.last_detected_at>=$2))`, today, now.Add(-dismissalMemory))
	batch.Queue(`DELETE FROM data_quality_alerts WHERE closed_at<$1`, now.Add(-closedRetention))
	batch.Queue(`UPDATE data_quality_state SET evaluated_at=$1,duration_ms=$2,schedule_version=$3,known_checks=$4,undetermined=$5 WHERE singleton`,
		now, time.Since(started).Milliseconds(), version, known, result.Undetermined)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return Result{}, failed
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, failed
	}
	return result, nil
}

// rank is the seriousness of a check, 0 for the most serious.
func rank(key string) int {
	if index := slices.IndexFunc(checks, func(check Check) bool { return check.Key == key }); index >= 0 {
		return index
	}
	return len(checks)
}

// progress is what decides of the next evaluation.
type progress struct {
	version, evaluatedVersion int64
	publishedAt, evaluatedAt  *time.Time
}

func (s *Store) progress(ctx context.Context) (progress, error) {
	var p progress
	err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT version FROM schedule_snapshot WHERE singleton),0),
	(SELECT max(last_publication_at) FROM screening_history_providers),schedule_version,evaluated_at
FROM data_quality_state WHERE singleton`).Scan(&p.version, &p.publishedAt, &p.evaluatedVersion, &p.evaluatedAt)
	if err != nil {
		return progress{}, errors.New("read data quality progress failed")
	}
	return p, nil
}

// Alert is one open alert, or the last one of a dismissal.
type Alert struct {
	ID        int64  `json:"id,string"`
	Check     string `json:"check"`
	TheaterID string `json:"theater_id"`
	Name      string `json:"name"`
	City      string `json:"city"`
	Provider  string `json:"provider"`
	// Published is false for a cinema without a public page any more.
	Published bool      `json:"published"`
	Message   string    `json:"message"`
	Since     time.Time `json:"since"`
}

// Dismissal is an alert declared normal. Closed tells that its problem is gone
// for now: it would stay hidden if it came back.
type Dismissal struct {
	Alert
	Closed      bool      `json:"closed"`
	Reason      string    `json:"reason"`
	Until       *string   `json:"until"`
	DismissedAt time.Time `json:"dismissed_at"`
}

// Overview is the content of the admin page.
type Overview struct {
	// EvaluatedAt is null before the first evaluation.
	EvaluatedAt *time.Time `json:"evaluated_at"`
	// Undetermined counts the cinemas that cannot be judged before the programme
	// of the next cinema week.
	Undetermined int             `json:"undetermined"`
	Checks       []CheckOverview `json:"checks"`
	Alerts       []Alert         `json:"alerts"`
	Dismissed    []Dismissal     `json:"dismissed"`
}

type CheckOverview struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Severity Severity `json:"severity"`
}

const alertColumns = `a.id,a.check_key,a.theater_id,a.theater_name,a.city,a.provider,
	EXISTS (SELECT 1 FROM theaters t JOIN schedule_snapshot s ON s.singleton AND s.version=t.generation_id WHERE t.id=a.theater_id),
	a.message,a.first_detected_at`

func alertFields(alert *Alert) []any {
	return []any{&alert.ID, &alert.Check, &alert.TheaterID, &alert.Name, &alert.City, &alert.Provider, &alert.Published, &alert.Message, &alert.Since}
}

// Overview lists the open alerts, by check then from the busiest cinema, and
// the dismissals in force, the latest first.
func (s *Store) Overview(ctx context.Context, now time.Time) (Overview, error) {
	failed := errors.New("read data quality alerts failed")
	overview := Overview{Checks: make([]CheckOverview, 0, len(checks))}
	keys := make([]string, 0, len(checks))
	for _, check := range checks {
		overview.Checks = append(overview.Checks, CheckOverview{Key: check.Key, Title: check.Title, Severity: check.Severity})
		keys = append(keys, check.Key)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Overview{}, failed
	}
	defer rollback(tx)
	if err := tx.QueryRow(ctx, `SELECT evaluated_at,undetermined FROM data_quality_state WHERE singleton`).Scan(&overview.EvaluatedAt, &overview.Undetermined); err != nil {
		return Overview{}, failed
	}
	today := now.In(paris).Format(time.DateOnly)
	rows, err := tx.Query(ctx, `SELECT `+alertColumns+` FROM data_quality_alerts a LEFT JOIN `+activeDismissalSQL+`
WHERE a.closed_at IS NULL AND d.topic IS NULL AND a.check_key=ANY($2)
ORDER BY array_position($2,a.check_key),a.weight DESC,lower(a.theater_name),a.theater_id`, today, keys)
	if err != nil {
		return Overview{}, failed
	}
	overview.Alerts, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Alert, error) {
		var alert Alert
		err := row.Scan(alertFields(&alert)...)
		return alert, err
	})
	if err != nil {
		return Overview{}, failed
	}
	rows, err = tx.Query(ctx, `SELECT `+alertColumns+`,a.closed_at IS NOT NULL,d.reason,to_char(d.until,'YYYY-MM-DD'),d.dismissed_at
FROM (SELECT DISTINCT ON (topic,theater_id) * FROM data_quality_alerts WHERE check_key=ANY($2)
	ORDER BY topic,theater_id,closed_at IS NULL DESC,last_detected_at DESC,id DESC) a
JOIN `+activeDismissalSQL+` ORDER BY d.dismissed_at DESC,a.id DESC`, today, keys)
	if err != nil {
		return Overview{}, failed
	}
	overview.Dismissed, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Dismissal, error) {
		var dismissal Dismissal
		err := row.Scan(append(alertFields(&dismissal.Alert), &dismissal.Closed, &dismissal.Reason, &dismissal.Until, &dismissal.DismissedAt)...)
		return dismissal, err
	})
	if err != nil {
		return Overview{}, failed
	}
	return overview, nil
}

// Dismiss declares an open alert normal. until is its last day in Paris, as
// YYYY-MM-DD, or empty.
func (s *Store) Dismiss(ctx context.Context, id int64, reason, until string, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO data_quality_dismissals (topic,theater_id,reason,until,dismissed_at)
SELECT topic,theater_id,$2,nullif($3,'')::date,$4 FROM data_quality_alerts WHERE id=$1 AND closed_at IS NULL
ON CONFLICT (topic,theater_id) DO UPDATE SET reason=excluded.reason,until=excluded.until,dismissed_at=excluded.dismissed_at`, id, reason, until, now)
	if err != nil {
		return errors.New("dismiss data quality alert failed")
	}
	if tag.RowsAffected() == 0 {
		return ErrAlertNotFound
	}
	return nil
}

// Restore cancels the dismissal that covers an alert, open or not.
func (s *Store) Restore(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM data_quality_dismissals d USING data_quality_alerts a WHERE a.id=$1 AND d.topic=a.topic AND d.theater_id=a.theater_id`, id)
	if err != nil {
		return errors.New("restore data quality alert failed")
	}
	if tag.RowsAffected() == 0 {
		return ErrAlertNotFound
	}
	return nil
}

// pendingNotifications lists the new alerts to send, in the order of the page.
func (s *Store) pendingNotifications(ctx context.Context, now time.Time) ([]Alert, error) {
	keys := make([]string, 0, len(checks))
	for _, check := range checks {
		keys = append(keys, check.Key)
	}
	rows, err := s.pool.Query(ctx, `SELECT `+alertColumns+` FROM data_quality_alerts a LEFT JOIN `+activeDismissalSQL+`
WHERE a.closed_at IS NULL AND a.notify AND a.notified_at IS NULL AND d.topic IS NULL AND a.check_key=ANY($2)
	AND a.last_detected_at-a.first_detected_at>=$3::interval AND a.first_detected_at>$4
ORDER BY array_position($2,a.check_key),a.weight DESC,lower(a.theater_name),a.theater_id`, now.In(paris).Format(time.DateOnly), keys, confirmation, now.Add(-notificationWindow))
	if err != nil {
		return nil, errors.New("read data quality notifications failed")
	}
	alerts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Alert, error) {
		var alert Alert
		err := row.Scan(alertFields(&alert)...)
		return alert, err
	})
	if err != nil {
		return nil, errors.New("read data quality notifications failed")
	}
	return alerts, nil
}

func (s *Store) markNotified(ctx context.Context, alerts []Alert, now time.Time) error {
	ids := make([]int64, 0, len(alerts))
	for _, alert := range alerts {
		ids = append(ids, alert.ID)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE data_quality_alerts SET notified_at=$2 WHERE id=ANY($1)`, ids, now); err != nil {
		return errors.New("save data quality notification failed")
	}
	return nil
}
