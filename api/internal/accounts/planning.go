package accounts

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"messeances/api/internal/schedule"
)

const (
	// MaxPlanningItems caps upcoming showtimes only: past ones stay as
	// history without counting.
	MaxPlanningItems      = 1000
	MaxPlanningBlocks     = 50
	maxPlanningBlockLabel = 60
	planningMinutesPerDay = 24 * 60
	planningEarliestYear  = 2000
	planningLatestYear    = 2100
)

var (
	ErrPlanningItemNotFound  = errors.New("planning item not found")
	ErrPlanningItemLimit     = errors.New("planning item limit reached")
	ErrPlanningBlockNotFound = errors.New("planning block not found")
	ErrPlanningBlockLimit    = errors.New("planning block limit reached")
	// ErrPlanningShowtimeNotFound means the showtime is not, or no longer,
	// published, so it cannot be added.
	ErrPlanningShowtimeNotFound = errors.New("planning showtime not found")
)

var (
	planningIdentifier  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
	planningProvider    = regexp.MustCompile(`^[a-z][a-z0-9]{1,31}$`)
	planningClockFormat = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// PlanningItemView is one planned showtime as copied from the published
// schedule. Listed is set by the HTTP layer from the current schedule: true
// when the showtime is still published, false when its cinema publishes that
// date without it, null when unknown (past days, missing cinema).
type PlanningItemView struct {
	ID                     string     `json:"id"`
	ShowtimeID             string     `json:"showtime_id"`
	Provider               string     `json:"provider"`
	TheaterID              string     `json:"theater_id"`
	TheaterProvider        string     `json:"theater_provider"`
	TheaterSlug            string     `json:"theater_slug"`
	TheaterName            string     `json:"theater_name"`
	City                   string     `json:"city"`
	CitySlug               string     `json:"city_slug"`
	MovieSlug              string     `json:"movie_slug"`
	MovieTitle             string     `json:"movie_title"`
	MovieOriginalLanguage  *string    `json:"movie_original_language"`
	MovieRuntimeMinutes    int        `json:"movie_runtime_minutes"`
	ServiceDate            string     `json:"service_date"`
	StartTime              time.Time  `json:"start_time"`
	EndTime                time.Time  `json:"end_time"`
	EstimatedEndTime       *time.Time `json:"estimated_end_time"`
	EstimatedEndAdsMinutes *int       `json:"estimated_end_ads_minutes"`
	Language               string     `json:"language"`
	Format                 string     `json:"format"`
	Room                   string     `json:"room"`
	BookingURL             *string    `json:"booking_url"`
	MovieURL               *string    `json:"movie_url"`
	PosterURL              *string    `json:"poster_url"`
	BackdropURL            *string    `json:"backdrop_url"`
	Listed                 *bool      `json:"listed"`
	CreatedAt              time.Time  `json:"created_at"`
}

// PlanningBlockView is a span of unavailable hours, in Paris wall-clock time.
// Date is set for a one-off block; Weekdays (ISO, 1 = Monday) otherwise.
type PlanningBlockView struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Start     string    `json:"start"`
	End       string    `json:"end"`
	Date      *string   `json:"date"`
	Weekdays  []int     `json:"weekdays"`
	CreatedAt time.Time `json:"created_at"`
}

type PlanningView struct {
	Username  string              `json:"username"`
	Items     []PlanningItemView  `json:"items"`
	Blocks    []PlanningBlockView `json:"blocks"`
	MaxItems  int                 `json:"max_items"`
	MaxBlocks int                 `json:"max_blocks"`
	// DefaultView is the view the planning opens with when a link names none.
	DefaultView string `json:"default_view"`
}

// Planning views, named like the planning page query values.
const (
	PlanningViewDay       = "jour"
	PlanningViewThreeDays = "3-jours"
	PlanningViewWeek      = "semaine"
	PlanningViewMonth     = "mois"
)

// ValidPlanningView reports whether a view can be the default view.
func ValidPlanningView(view string) bool {
	return view == PlanningViewDay || view == PlanningViewThreeDays || view == PlanningViewWeek || view == PlanningViewMonth
}

// PlanningBlockInput is the raw form of a block, validated by the service.
type PlanningBlockInput struct {
	Label    string
	Start    string
	End      string
	Date     string
	Weekdays string
}

type planningBlock struct {
	label       string
	start, end  int
	date        *string
	weekdayBits int
}

func parsePlanningClock(raw string, allowMidnightEnd bool) (int, error) {
	if allowMidnightEnd && raw == "24:00" {
		return planningMinutesPerDay, nil
	}
	if !planningClockFormat.MatchString(raw) {
		return 0, ErrInvalidInput
	}
	hours, _ := strconv.Atoi(raw[:2])
	minutes, _ := strconv.Atoi(raw[3:])
	return hours*60 + minutes, nil
}

func formatPlanningClock(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

func normalizePlanningBlock(in PlanningBlockInput) (planningBlock, error) {
	var block planningBlock
	if !utf8.ValidString(in.Label) {
		return block, ErrInvalidInput
	}
	block.label = strings.Join(strings.Fields(in.Label), " ")
	if utf8.RuneCountInString(block.label) > maxPlanningBlockLabel || strings.ContainsFunc(block.label, unicode.IsControl) {
		return block, ErrInvalidInput
	}
	var err error
	if block.start, err = parsePlanningClock(in.Start, false); err != nil {
		return block, err
	}
	if block.end, err = parsePlanningClock(in.End, true); err != nil {
		return block, err
	}
	if block.end <= block.start {
		return block, ErrInvalidInput
	}
	switch {
	case in.Date != "" && in.Weekdays == "":
		date, err := time.Parse(time.DateOnly, in.Date)
		if err != nil || date.Format(time.DateOnly) != in.Date || date.Year() < planningEarliestYear || date.Year() > planningLatestYear {
			return block, ErrInvalidInput
		}
		value := date.Format(time.DateOnly)
		block.date = &value
	case in.Date == "" && in.Weekdays != "":
		for _, part := range strings.Split(in.Weekdays, ",") {
			day, err := strconv.Atoi(part)
			if err != nil || strconv.Itoa(day) != part || day < 1 || day > 7 || block.weekdayBits&(1<<(day-1)) != 0 {
				return block, ErrInvalidInput
			}
			block.weekdayBits |= 1 << (day - 1)
		}
	default:
		return block, ErrInvalidInput
	}
	return block, nil
}

func planningWeekdays(bits int) []int {
	days := []int{}
	for day := 1; day <= 7; day++ {
		if bits&(1<<(day-1)) != 0 {
			days = append(days, day)
		}
	}
	return days
}

func parsePlanningID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return 0, ErrInvalidInput
	}
	return id, nil
}

func optionalText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

// ValidPlanningShowtimeKey reports whether a cinema/showtime pair is
// syntactically acceptable, before any schedule lookup.
func ValidPlanningShowtimeKey(theaterID, showtimeID string) bool {
	return planningIdentifier.MatchString(theaterID) && planningIdentifier.MatchString(showtimeID)
}

// readPlanning requires the authorized account lock.
func readPlanning(ctx context.Context, tx pgx.Tx, a account) (PlanningView, error) {
	view := PlanningView{Username: *a.username, Items: []PlanningItemView{}, Blocks: []PlanningBlockView{}, MaxItems: MaxPlanningItems, MaxBlocks: MaxPlanningBlocks, DefaultView: PlanningViewWeek}
	err := tx.QueryRow(ctx, `SELECT default_view FROM account_planning_preferences WHERE account_id=$1`, a.id).Scan(&view.DefaultView)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return view, ErrUnavailable
	}
	rows, err := tx.Query(ctx, `SELECT id,showtime_id,provider,theater_id,theater_provider,theater_slug,theater_name,city,city_slug,movie_slug,movie_title,movie_original_language,movie_runtime_minutes,service_date::text,start_time,end_time,estimated_end_time,estimated_end_ads_minutes,language,format,room,booking_url,poster_url,backdrop_url,created_at
 FROM account_planning_items WHERE account_id=$1 ORDER BY start_time,id`, a.id)
	if err != nil {
		return view, ErrUnavailable
	}
	for rows.Next() {
		var item PlanningItemView
		var id int64
		if err := rows.Scan(&id, &item.ShowtimeID, &item.Provider, &item.TheaterID, &item.TheaterProvider, &item.TheaterSlug, &item.TheaterName, &item.City, &item.CitySlug, &item.MovieSlug, &item.MovieTitle, &item.MovieOriginalLanguage, &item.MovieRuntimeMinutes, &item.ServiceDate, &item.StartTime, &item.EndTime, &item.EstimatedEndTime, &item.EstimatedEndAdsMinutes, &item.Language, &item.Format, &item.Room, &item.BookingURL, &item.PosterURL, &item.BackdropURL, &item.CreatedAt); err != nil {
			rows.Close()
			return view, ErrUnavailable
		}
		item.ID = strconv.FormatInt(id, 10)
		item.StartTime, item.EndTime, item.CreatedAt = item.StartTime.UTC(), item.EndTime.UTC(), item.CreatedAt.UTC()
		if item.EstimatedEndTime != nil {
			end := item.EstimatedEndTime.UTC()
			item.EstimatedEndTime = &end
		}
		view.Items = append(view.Items, item)
	}
	rows.Close()
	if rows.Err() != nil {
		return view, ErrUnavailable
	}
	rows, err = tx.Query(ctx, `SELECT id,label,start_minute,end_minute,block_date::text,weekdays,created_at FROM account_planning_blocks WHERE account_id=$1 ORDER BY id`, a.id)
	if err != nil {
		return view, ErrUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var block PlanningBlockView
		var id int64
		var start, end, weekdays int16
		if err := rows.Scan(&id, &block.Label, &start, &end, &block.Date, &weekdays, &block.CreatedAt); err != nil {
			return view, ErrUnavailable
		}
		block.ID, block.CreatedAt = strconv.FormatInt(id, 10), block.CreatedAt.UTC()
		block.Start, block.End, block.Weekdays = formatPlanningClock(int(start)), formatPlanningClock(int(end)), planningWeekdays(int(weekdays))
		view.Blocks = append(view.Blocks, block)
	}
	if rows.Err() != nil {
		return view, ErrUnavailable
	}
	return view, nil
}

func (s *Service) Planning(ctx context.Context, rawSession string) (PlanningView, error) {
	var view PlanningView
	err := s.store.withTransaction(ctx, func(tx pgx.Tx) error {
		a, _, err := s.authorize(ctx, tx, rawSession, true)
		if err != nil {
			return err
		}
		view, err = readPlanning(ctx, tx, a)
		return err
	})
	if err != nil {
		return PlanningView{}, err
	}
	return view, nil
}

func (s *Service) planningMutation(ctx context.Context, rawSession, expectedUsername string, mutate func(pgx.Tx, account) error) (PlanningView, error) {
	var view PlanningView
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
		view, err = readPlanning(ctx, tx, a)
		return err
	})
	if err != nil {
		return PlanningView{}, err
	}
	return view, nil
}

// AddPlanningItem copies a published showtime into the planning. Adding a
// showtime already planned refreshes its copy and keeps its identity.
func (s *Service) AddPlanningItem(ctx context.Context, rawSession, expectedUsername string, showtime schedule.PlanningShowtime) (PlanningView, error) {
	if !ValidPlanningShowtimeKey(showtime.Theater.ID, showtime.ID) || !planningProvider.MatchString(string(showtime.Provider)) || !planningProvider.MatchString(string(showtime.Theater.Provider)) {
		return PlanningView{}, ErrInvalidInput
	}
	var publicMovieID *int64
	if showtime.PublicMovieID > 0 {
		publicMovieID = &showtime.PublicMovieID
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		var upcoming int
		var present bool
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE start_time>$4), coalesce(bool_or(theater_id=$2 AND showtime_id=$3),false) FROM account_planning_items WHERE account_id=$1`, a.id, showtime.Theater.ID, showtime.ID, s.now().UTC()).Scan(&upcoming, &present); err != nil {
			return ErrUnavailable
		}
		if !present && upcoming >= MaxPlanningItems {
			return ErrPlanningItemLimit
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_planning_items(account_id,theater_id,showtime_id,provider,theater_provider,theater_slug,theater_name,city,city_slug,public_movie_id,movie_slug,movie_title,movie_original_language,movie_runtime_minutes,service_date,start_time,end_time,estimated_end_time,estimated_end_ads_minutes,language,format,room,booking_url,poster_url,backdrop_url,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::date,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)
 ON CONFLICT (account_id,theater_id,showtime_id) DO UPDATE SET provider=EXCLUDED.provider,theater_provider=EXCLUDED.theater_provider,theater_slug=EXCLUDED.theater_slug,theater_name=EXCLUDED.theater_name,city=EXCLUDED.city,city_slug=EXCLUDED.city_slug,public_movie_id=EXCLUDED.public_movie_id,movie_slug=EXCLUDED.movie_slug,movie_title=EXCLUDED.movie_title,movie_original_language=EXCLUDED.movie_original_language,movie_runtime_minutes=EXCLUDED.movie_runtime_minutes,service_date=EXCLUDED.service_date,start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,estimated_end_time=EXCLUDED.estimated_end_time,estimated_end_ads_minutes=EXCLUDED.estimated_end_ads_minutes,language=EXCLUDED.language,format=EXCLUDED.format,room=EXCLUDED.room,booking_url=EXCLUDED.booking_url,poster_url=EXCLUDED.poster_url,backdrop_url=EXCLUDED.backdrop_url`,
			a.id, showtime.Theater.ID, showtime.ID, string(showtime.Provider), string(showtime.Theater.Provider), showtime.Theater.Slug, showtime.Theater.Name, showtime.Theater.City, showtime.Theater.CitySlug,
			publicMovieID, showtime.Movie.Slug, showtime.Movie.Title, optionalText(showtime.Movie.OriginalLanguage), max(showtime.Movie.RuntimeMinutes, 0),
			showtime.ServiceDate, showtime.StartTime.UTC(), showtime.EndTime.UTC(), showtime.EstimatedEndTime, showtime.EstimatedEndAdsMinutes,
			string(showtime.Language), string(showtime.Format), showtime.Room, optionalText(showtime.BookingURL), optionalText(showtime.PosterURL), optionalText(showtime.BackdropURL), s.now().UTC())
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

func (s *Service) DeletePlanningItem(ctx context.Context, rawSession, expectedUsername, rawID string) (PlanningView, error) {
	id, err := parsePlanningID(rawID)
	if err != nil {
		return PlanningView{}, err
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		tag, err := tx.Exec(ctx, `DELETE FROM account_planning_items WHERE account_id=$1 AND id=$2`, a.id, id)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() == 0 {
			return ErrPlanningItemNotFound
		}
		return nil
	})
}

func (s *Service) CreatePlanningBlock(ctx context.Context, rawSession, expectedUsername string, input PlanningBlockInput) (PlanningView, error) {
	block, err := normalizePlanningBlock(input)
	if err != nil {
		return PlanningView{}, err
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_planning_blocks WHERE account_id=$1`, a.id).Scan(&count); err != nil {
			return ErrUnavailable
		}
		if count >= MaxPlanningBlocks {
			return ErrPlanningBlockLimit
		}
		now := s.now().UTC()
		_, err := tx.Exec(ctx, `INSERT INTO account_planning_blocks(account_id,label,start_minute,end_minute,block_date,weekdays,created_at,updated_at) VALUES($1,$2,$3,$4,$5::date,$6,$7,$7)`,
			a.id, block.label, block.start, block.end, block.date, block.weekdayBits, now)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

func (s *Service) UpdatePlanningBlock(ctx context.Context, rawSession, expectedUsername, rawID string, input PlanningBlockInput) (PlanningView, error) {
	id, err := parsePlanningID(rawID)
	if err != nil {
		return PlanningView{}, err
	}
	block, err := normalizePlanningBlock(input)
	if err != nil {
		return PlanningView{}, err
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		tag, err := tx.Exec(ctx, `UPDATE account_planning_blocks SET label=$3,start_minute=$4,end_minute=$5,block_date=$6::date,weekdays=$7,updated_at=greatest(created_at,$8) WHERE account_id=$1 AND id=$2`,
			a.id, id, block.label, block.start, block.end, block.date, block.weekdayBits, s.now().UTC())
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() == 0 {
			return ErrPlanningBlockNotFound
		}
		return nil
	})
}

func (s *Service) DeletePlanningBlock(ctx context.Context, rawSession, expectedUsername, rawID string) (PlanningView, error) {
	id, err := parsePlanningID(rawID)
	if err != nil {
		return PlanningView{}, err
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		tag, err := tx.Exec(ctx, `DELETE FROM account_planning_blocks WHERE account_id=$1 AND id=$2`, a.id, id)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() == 0 {
			return ErrPlanningBlockNotFound
		}
		return nil
	})
}

// PlanningListingKeys lists the schedule keys of the planned showtimes.
func (v PlanningView) PlanningListingKeys() []schedule.PlanningKey {
	keys := make([]schedule.PlanningKey, 0, len(v.Items))
	for _, item := range v.Items {
		keys = append(keys, schedule.PlanningKey{TheaterID: item.TheaterID, ShowtimeID: item.ShowtimeID, ServiceDate: item.ServiceDate})
	}
	return keys
}

// ApplyPlanningListings shows listed showtimes with their current published
// data and flags those their cinema no longer publishes. Stored copies are
// left untouched: reads never write.
func (v *PlanningView) ApplyPlanningListings(listed map[schedule.PlanningKey]schedule.PlanningShowtime, missing map[schedule.PlanningKey]bool) {
	for index := range v.Items {
		item := &v.Items[index]
		key := schedule.PlanningKey{TheaterID: item.TheaterID, ShowtimeID: item.ShowtimeID, ServiceDate: item.ServiceDate}
		if live, ok := listed[key]; ok {
			value := true
			item.Listed = &value
			item.refresh(live)
		} else if missing[key] {
			value := false
			item.Listed = &value
		}
	}
}

func (item *PlanningItemView) refresh(live schedule.PlanningShowtime) {
	item.Provider, item.TheaterProvider = string(live.Provider), string(live.Theater.Provider)
	item.TheaterSlug, item.TheaterName, item.City, item.CitySlug = live.Theater.Slug, live.Theater.Name, live.Theater.City, live.Theater.CitySlug
	item.MovieSlug, item.MovieTitle, item.MovieOriginalLanguage = live.Movie.Slug, live.Movie.Title, optionalText(live.Movie.OriginalLanguage)
	item.MovieRuntimeMinutes = max(live.Movie.RuntimeMinutes, 0)
	item.StartTime, item.EndTime = live.StartTime.UTC(), live.EndTime.UTC()
	item.EstimatedEndTime, item.EstimatedEndAdsMinutes = live.EstimatedEndTime, live.EstimatedEndAdsMinutes
	item.Language, item.Format, item.Room = string(live.Language), string(live.Format), live.Room
	item.BookingURL, item.PosterURL, item.BackdropURL = optionalText(live.BookingURL), optionalText(live.PosterURL), optionalText(live.BackdropURL)
	// The source film page is never stored: only a listed showtime links it.
	item.MovieURL = live.MovieURL
}

// SavePlanningPreferences sets the view the planning opens with.
func (s *Service) SavePlanningPreferences(ctx context.Context, rawSession, expectedUsername, defaultView string) (PlanningView, error) {
	if !ValidPlanningView(defaultView) {
		return PlanningView{}, ErrInvalidInput
	}
	return s.planningMutation(ctx, rawSession, expectedUsername, func(tx pgx.Tx, a account) error {
		_, err := tx.Exec(ctx, `INSERT INTO account_planning_preferences(account_id,default_view,updated_at) VALUES($1,$2,$3)
 ON CONFLICT (account_id) DO UPDATE SET default_view=EXCLUDED.default_view,updated_at=EXCLUDED.updated_at`, a.id, defaultView, s.now().UTC())
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
}
