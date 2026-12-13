package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

const (
	planningAlertAccountBatch = 200
	// The morning summary is prepared before the 08:00 email digest, and is
	// still sent until noon when the service was unavailable at 07:30.
	planningSummaryMinute       = 7*60 + 30
	planningSummaryLatestMinute = 12 * 60
	planningSummaryShowtimes    = 8

	PlanningChangeUnlisted = "unlisted"
	PlanningChangeMoved    = "moved"
)

// PlanningAlertShowtime is the copy of a planned showtime a planning alert
// announces, kept in the inbox entry so it stays readable after the
// showtime leaves the planning.
type PlanningAlertShowtime struct {
	ItemID            string     `json:"item_id"`
	MovieTitle        string     `json:"movie_title"`
	MovieSlug         string     `json:"movie_slug"`
	TheaterName       string     `json:"theater_name"`
	TheaterSlug       string     `json:"theater_slug"`
	ServiceDate       string     `json:"service_date"`
	StartTime         time.Time  `json:"start_time"`
	PreviousStartTime *time.Time `json:"previous_start_time,omitempty"`
	PosterURL         *string    `json:"poster_url"`
	BackdropURL       *string    `json:"backdrop_url"`
}

// PlanningAlert is the payload of a planning inbox entry: one showtime for
// reminders and changes, the day's first showtimes for the summary.
type PlanningAlert struct {
	// Change is "unlisted" or "moved" for change alerts.
	Change string `json:"change,omitempty"`
	// LeadMinutes is the reminder delay chosen in the alert.
	LeadMinutes int `json:"lead_minutes,omitempty"`
	// Date is the Paris day of a summary.
	Date      string                  `json:"date,omitempty"`
	Showtimes []PlanningAlertShowtime `json:"showtimes"`
	// Total counts every showtime of a summary, beyond those listed.
	Total int `json:"total"`
}

// PlanningListings looks planned showtimes up in the published schedule; see
// schedule.Service.PlanningListings.
type PlanningListings func([]schedule.PlanningKey) (map[schedule.PlanningKey]schedule.PlanningShowtime, map[schedule.PlanningKey]bool)

type PlanningAlertResult struct {
	Accounts, Notifications, Refreshed int
	Busy                               bool
}

type planningAlertRule struct {
	id, account int64
	kind        string
	lead        int
}

type planningAlertItem struct {
	PlanningAlertShowtime
	id, account         int64
	theaterID, showtime string
	missing             bool
	previous            *time.Time
}

type planningAlertEntry struct {
	account, rule int64
	kind, key     string
	payload       PlanningAlert
}

// SweepPlanningAlerts delivers due planning alerts of every account that has
// one enabled. Planned showtimes the cinema moved are refreshed first, so
// reminders follow the current time. Entries are once-only by key, so
// replicas and restarts never repeat an alert.
func (s *Service) SweepPlanningAlerts(ctx context.Context, listings PlanningListings) (PlanningAlertResult, error) {
	var result PlanningAlertResult
	if !s.planningAlertMu.TryLock() {
		result.Busy = true
		return result, nil
	}
	defer s.planningAlertMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	location := parisLocation()
	var after int64
	for {
		var owners []int64
		err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT DISTINCT account_id FROM account_notification_rules WHERE enabled AND kind IN ('planning_reminder','planning_change','planning_summary') AND account_id>$1 ORDER BY 1 LIMIT $2`, after, planningAlertAccountBatch)
			if err != nil {
				return ErrUnavailable
			}
			owners, err = pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return ErrUnavailable
			}
			return nil
		})
		if err != nil {
			return result, err
		}
		if len(owners) == 0 {
			return result, nil
		}
		after = owners[len(owners)-1]
		batch, err := s.deliverPlanningAlerts(ctx, owners, listings, location)
		if err != nil {
			return result, err
		}
		result.Accounts += batch.Accounts
		result.Notifications += batch.Notifications
		result.Refreshed += batch.Refreshed
		if len(owners) < planningAlertAccountBatch {
			return result, nil
		}
	}
}

func (s *Service) deliverPlanningAlerts(ctx context.Context, owners []int64, listings PlanningListings, location *time.Location) (PlanningAlertResult, error) {
	var result PlanningAlertResult
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout='10s'`); err != nil {
			return ErrUnavailable
		}
		// Account-first convention, in ID order. Accounts busy with a request
		// are retried at the next sweep.
		rows, err := tx.Query(ctx, `SELECT id FROM accounts WHERE id=ANY($1) ORDER BY id FOR UPDATE SKIP LOCKED`, owners)
		if err != nil {
			return ErrUnavailable
		}
		locked, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return ErrUnavailable
		}
		if len(locked) == 0 {
			return nil
		}
		result.Accounts = len(locked)
		now := s.now().UTC()
		rules, err := readPlanningAlertRules(ctx, tx, locked)
		if err != nil {
			return err
		}
		items, err := readPlanningAlertItems(ctx, tx, locked, now)
		if err != nil {
			return err
		}
		if listings != nil && len(items) > 0 {
			refreshed, err := refreshPlanningAlertItems(ctx, tx, items, listings)
			if err != nil {
				return err
			}
			result.Refreshed = refreshed
		}
		entries := planningAlertEntries(rules, items, now, location)
		inserted := []int64{}
		for _, entry := range entries {
			id, err := writePlanningAlert(ctx, tx, entry, now)
			if err != nil {
				return err
			}
			if id > 0 {
				inserted = append(inserted, id)
			}
		}
		result.Notifications = len(inserted)
		if len(inserted) == 0 {
			return nil
		}
		if err := s.enqueuePush(ctx, tx, inserted, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM account_notifications WHERE id IN (SELECT id FROM (
 SELECT id,row_number() OVER (PARTITION BY account_id ORDER BY id DESC) n FROM account_notifications WHERE account_id=ANY($1)) ranked WHERE n>$2)`, locked, maxStoredNotifications); err != nil {
			return ErrUnavailable
		}
		return nil
	})
	return result, err
}

func readPlanningAlertRules(ctx context.Context, tx pgx.Tx, accounts []int64) ([]planningAlertRule, error) {
	rows, err := tx.Query(ctx, `SELECT id,account_id,kind,coalesce(lead_minutes,0) FROM account_notification_rules
 WHERE enabled AND kind IN ('planning_reminder','planning_change','planning_summary') AND account_id=ANY($1) ORDER BY account_id,id`, accounts)
	if err != nil {
		return nil, ErrUnavailable
	}
	rules, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (planningAlertRule, error) {
		var r planningAlertRule
		err := row.Scan(&r.id, &r.account, &r.kind, &r.lead)
		return r, err
	})
	if err != nil {
		return nil, ErrUnavailable
	}
	return rules, nil
}

// readPlanningAlertItems reads the showtimes still to come.
func readPlanningAlertItems(ctx context.Context, tx pgx.Tx, accounts []int64, now time.Time) ([]*planningAlertItem, error) {
	rows, err := tx.Query(ctx, `SELECT id,account_id,theater_id,showtime_id,service_date::text,start_time,movie_title,movie_slug,theater_name,city,theater_slug,poster_url,backdrop_url
 FROM account_planning_items WHERE account_id=ANY($1) AND start_time>$2 ORDER BY account_id,start_time,id`, accounts, now)
	if err != nil {
		return nil, ErrUnavailable
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*planningAlertItem, error) {
		item := &planningAlertItem{}
		var city string
		err := row.Scan(&item.id, &item.account, &item.theaterID, &item.showtime, &item.ServiceDate, &item.StartTime, &item.MovieTitle, &item.MovieSlug, &item.TheaterName, &city, &item.TheaterSlug, &item.PosterURL, &item.BackdropURL)
		// Alerts name the cinema as the site shows it: "Megarama Annecy".
		item.TheaterName = schedule.TheaterDisplayName(item.TheaterName, city)
		item.ItemID, item.StartTime = strconv.FormatInt(item.id, 10), item.StartTime.UTC()
		return item, err
	})
	if err != nil {
		return nil, ErrUnavailable
	}
	return items, nil
}

// refreshPlanningAlertItems copies the current data of showtimes the cinema
// moved and flags those it no longer lists.
func refreshPlanningAlertItems(ctx context.Context, tx pgx.Tx, items []*planningAlertItem, listings PlanningListings) (int, error) {
	keys := make([]schedule.PlanningKey, 0, len(items))
	for _, item := range items {
		keys = append(keys, schedule.PlanningKey{TheaterID: item.theaterID, ShowtimeID: item.showtime, ServiceDate: item.ServiceDate})
	}
	listed, missing := listings(keys)
	refreshed := 0
	for index, item := range items {
		key := keys[index]
		if missing[key] {
			item.missing = true
			continue
		}
		live, ok := listed[key]
		if !ok || live.StartTime.Equal(item.StartTime) {
			continue
		}
		if err := refreshPlanningCopy(ctx, tx, item.account, item.id, live); err != nil {
			return refreshed, err
		}
		previous := item.StartTime
		item.previous = &previous
		item.StartTime, item.ServiceDate = live.StartTime.UTC(), live.ServiceDate
		item.MovieTitle, item.MovieSlug = live.Movie.Title, live.Movie.Slug
		item.TheaterName, item.TheaterSlug = schedule.TheaterDisplayName(live.Theater.Name, live.Theater.City), live.Theater.Slug
		item.PosterURL, item.BackdropURL = optionalText(live.PosterURL), optionalText(live.BackdropURL)
		refreshed++
	}
	return refreshed, nil
}

func refreshPlanningCopy(ctx context.Context, tx pgx.Tx, account, id int64, live schedule.PlanningShowtime) error {
	var publicMovieID *int64
	if live.PublicMovieID > 0 {
		publicMovieID = &live.PublicMovieID
	}
	_, err := tx.Exec(ctx, `UPDATE account_planning_items SET provider=$3,theater_provider=$4,theater_slug=$5,theater_name=$6,city=$7,city_slug=$8,public_movie_id=$9,movie_slug=$10,movie_title=$11,movie_original_language=$12,movie_runtime_minutes=$13,service_date=$14::date,start_time=$15,end_time=$16,estimated_end_time=$17,estimated_end_ads_minutes=$18,language=$19,format=$20,room=$21,booking_url=$22,poster_url=$23,backdrop_url=$24
 WHERE account_id=$1 AND id=$2`,
		account, id, string(live.Provider), string(live.Theater.Provider), live.Theater.Slug, live.Theater.Name, live.Theater.City, live.Theater.CitySlug,
		publicMovieID, live.Movie.Slug, live.Movie.Title, optionalText(live.Movie.OriginalLanguage), max(live.Movie.RuntimeMinutes, 0),
		live.ServiceDate, live.StartTime.UTC(), live.EndTime.UTC(), live.EstimatedEndTime, live.EstimatedEndAdsMinutes,
		string(live.Language), string(live.Format), live.Room, optionalText(live.BookingURL), optionalText(live.PosterURL), optionalText(live.BackdropURL))
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

// planningAlertEntries lists the alerts due now. Their keys make each one
// once-only: a reminder per showtime and start time, a change per showtime
// and new state, a summary per day.
func planningAlertEntries(rules []planningAlertRule, items []*planningAlertItem, now time.Time, location *time.Location) []planningAlertEntry {
	byAccount := map[int64][]*planningAlertItem{}
	for _, item := range items {
		byAccount[item.account] = append(byAccount[item.account], item)
	}
	local := now.In(location)
	today := local.Format(time.DateOnly)
	minute := local.Hour()*60 + local.Minute()
	entries := []planningAlertEntry{}
	for _, rule := range rules {
		for _, item := range byAccount[rule.account] {
			start := item.StartTime.Unix()
			switch rule.kind {
			case NotificationKindPlanningChange:
				if item.missing {
					entries = append(entries, planningAlertEntry{account: rule.account, rule: rule.id, kind: rule.kind, key: "unlisted:" + item.ItemID,
						payload: PlanningAlert{Change: PlanningChangeUnlisted, Showtimes: []PlanningAlertShowtime{item.PlanningAlertShowtime}, Total: 1}})
				} else if item.previous != nil {
					showtime := item.PlanningAlertShowtime
					showtime.PreviousStartTime = item.previous
					entries = append(entries, planningAlertEntry{account: rule.account, rule: rule.id, kind: rule.kind, key: "moved:" + item.ItemID + ":" + strconv.FormatInt(start, 10),
						payload: PlanningAlert{Change: PlanningChangeMoved, Showtimes: []PlanningAlertShowtime{showtime}, Total: 1}})
				}
			case NotificationKindPlanningReminder:
				if !item.missing && !item.StartTime.After(now.Add(time.Duration(rule.lead)*time.Minute)) {
					entries = append(entries, planningAlertEntry{account: rule.account, rule: rule.id, kind: rule.kind, key: "reminder:" + item.ItemID + ":" + strconv.FormatInt(start, 10),
						payload: PlanningAlert{LeadMinutes: rule.lead, Showtimes: []PlanningAlertShowtime{item.PlanningAlertShowtime}, Total: 1}})
				}
			}
		}
		if rule.kind != NotificationKindPlanningSummary || minute < planningSummaryMinute || minute >= planningSummaryLatestMinute {
			continue
		}
		summary := PlanningAlert{Date: today, Showtimes: []PlanningAlertShowtime{}}
		for _, item := range byAccount[rule.account] {
			if item.missing || item.StartTime.In(location).Format(time.DateOnly) != today {
				continue
			}
			summary.Total++
			if len(summary.Showtimes) < planningSummaryShowtimes {
				summary.Showtimes = append(summary.Showtimes, item.PlanningAlertShowtime)
			}
		}
		if summary.Total > 0 {
			entries = append(entries, planningAlertEntry{account: rule.account, rule: rule.id, kind: rule.kind, key: "summary:" + today, payload: summary})
		}
	}
	return entries
}

// writePlanningAlert returns the new inbox ID, or 0 when the alert was
// already delivered.
func writePlanningAlert(ctx context.Context, tx pgx.Tx, entry planningAlertEntry, now time.Time) (int64, error) {
	payload, err := json.Marshal(entry.payload)
	if err != nil {
		return 0, ErrUnavailable
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO account_notifications(account_id,rule_id,kind,movie_ids,theater_ids,event_count,last_event_id,created_at,planning,dedupe_key)
 VALUES($1,$2,$3,'{}','{}',$4,0,$5,$6,$7) ON CONFLICT (account_id,rule_id,dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING RETURNING id`,
		entry.account, entry.rule, entry.kind, max(entry.payload.Total, 1), now, payload, entry.key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, ErrUnavailable
	}
	return id, nil
}

// decodePlanningAlert reads an inbox payload; nil when absent or unreadable.
func decodePlanningAlert(raw []byte) *PlanningAlert {
	if len(raw) == 0 {
		return nil
	}
	var alert PlanningAlert
	if json.Unmarshal(raw, &alert) != nil {
		return nil
	}
	if alert.Showtimes == nil {
		alert.Showtimes = []PlanningAlertShowtime{}
	}
	return &alert
}

// parisLocation is the schedule time zone, loaded once.
var parisLocation = sync.OnceValue(func() *time.Location {
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return time.UTC
	}
	return location
})

var (
	frenchWeekdays = [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	frenchMonths   = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

// planningClock is a Paris wall-clock time such as "20h15".
func planningClock(t time.Time, location *time.Location) string {
	local := t.In(location)
	return strconv.Itoa(local.Hour()) + "h" + twoDigits(local.Minute())
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}

// planningDay names a Paris day relative to now: "aujourd’hui", "demain" or
// "mardi 8 décembre".
func planningDay(t, now time.Time, location *time.Location) string {
	day, today := t.In(location), now.In(location)
	switch day.Format(time.DateOnly) {
	case today.Format(time.DateOnly):
		return "aujourd’hui"
	case today.AddDate(0, 0, 1).Format(time.DateOnly):
		return "demain"
	}
	return frenchWeekdays[day.Weekday()] + " " + strconv.Itoa(day.Day()) + " " + frenchMonths[day.Month()-1]
}

// planningWhen is "aujourd’hui à 20h15".
func planningWhen(t, now time.Time, location *time.Location) string {
	return planningDay(t, now, location) + " à " + planningClock(t, location)
}

// planningAlertText is the wording shared by push messages and emails.
type planningAlertText struct {
	Tag, Title, Body string
}

func planningAlertWording(kind string, alert *PlanningAlert, now time.Time, location *time.Location) planningAlertText {
	if alert == nil || len(alert.Showtimes) == 0 {
		return planningAlertText{Tag: "Planning", Title: "Mon planning", Body: "Consultez votre planning."}
	}
	first := alert.Showtimes[0]
	switch kind {
	case NotificationKindPlanningSummary:
		parts := make([]string, 0, len(alert.Showtimes))
		for _, showtime := range alert.Showtimes {
			parts = append(parts, planningClock(showtime.StartTime, location)+" "+showtime.MovieTitle)
		}
		body := joinFrench(parts)
		if others := alert.Total - len(alert.Showtimes); others > 0 {
			body += " et " + strconv.Itoa(others) + " " + plural(others, "autre", "autres")
		}
		title := "Vos " + strconv.Itoa(alert.Total) + " séances aujourd’hui"
		if alert.Total == 1 {
			title = "Votre séance aujourd’hui"
		}
		return planningAlertText{Tag: "Mon planning du jour", Title: title, Body: body}
	case NotificationKindPlanningChange:
		if alert.Change == PlanningChangeMoved && first.PreviousStartTime != nil {
			return planningAlertText{Tag: "Horaire modifié", Title: first.MovieTitle,
				Body: "Séance déplacée : " + planningMove(*first.PreviousStartTime, first.StartTime, now, location) + " · " + first.TheaterName}
		}
		return planningAlertText{Tag: "Séance déprogrammée", Title: first.MovieTitle,
			Body: "La séance prévue " + planningWhen(first.StartTime, now, location) + " n’est plus programmée à " + first.TheaterName}
	}
	return planningAlertText{Tag: "Rappel de séance", Title: first.MovieTitle,
		Body: "Séance " + planningWhen(first.StartTime, now, location) + " · " + first.TheaterName}
}

// planningMove is "aujourd’hui, 17h00 → 18h00" within a day, otherwise
// "mardi 8 décembre à 20h15 → mercredi 9 décembre à 18h00".
func planningMove(previous, current, now time.Time, location *time.Location) string {
	if previous.In(location).Format(time.DateOnly) == current.In(location).Format(time.DateOnly) {
		return planningDay(current, now, location) + ", " + planningClock(previous, location) + " → " + planningClock(current, location)
	}
	return planningWhen(previous, now, location) + " → " + planningWhen(current, now, location)
}

func joinFrench(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	result := parts[0]
	for _, part := range parts[1 : len(parts)-1] {
		result += ", " + part
	}
	return result + " et " + parts[len(parts)-1]
}

// planningAlertPath opens the planning on the day the alert is about; the
// account's default view applies.
func planningAlertPath(alert *PlanningAlert) string {
	if alert != nil && alert.Date != "" {
		return "/compte/planning?date=" + alert.Date
	}
	if alert != nil && len(alert.Showtimes) > 0 && alert.Showtimes[0].ServiceDate != "" {
		return "/compte/planning?date=" + alert.Showtimes[0].ServiceDate
	}
	return "/compte/planning"
}

func renderPlanningPush(item NotificationView, id int64, now time.Time, location *time.Location) pushPayload {
	text := planningAlertWording(item.Kind, item.Planning, now, location)
	title := text.Title
	if item.Kind != NotificationKindPlanningSummary {
		title = text.Tag + " · " + text.Title
	}
	return pushPayload{Title: title, Body: text.Body, URL: planningAlertPath(item.Planning), Tag: "notification-" + strconv.FormatInt(id, 10)}
}

// planningReminderStart is the start of the showtime a reminder announces.
func planningReminderStart(item NotificationView) (time.Time, bool) {
	if item.Kind != NotificationKindPlanningReminder || item.Planning == nil || len(item.Planning.Showtimes) == 0 {
		return time.Time{}, false
	}
	return item.Planning.Showtimes[0].StartTime, true
}

func planningDigestLayout(origin string, item NotificationView, now time.Time, location *time.Location) digestItem {
	text := planningAlertWording(item.Kind, item.Planning, now, location)
	layout := digestItem{Tag: text.Tag, Title: text.Title, Detail: text.Body, ActionLabel: "Voir mon planning", ActionURL: origin + planningAlertPath(item.Planning)}
	if item.Planning != nil && len(item.Planning.Showtimes) > 0 && item.Kind != NotificationKindPlanningSummary {
		first := item.Planning.Showtimes[0]
		layout.Featured = &digestFilm{Title: first.MovieTitle, URL: layout.ActionURL, Poster: emailPoster(first.PosterURL), Initials: initials(first.MovieTitle)}
	}
	return layout
}
