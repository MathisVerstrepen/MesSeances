package cinemaimage

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
)

type Identity struct{ Provider, ProviderTheaterID string }
type Record struct {
	Revision            int64
	Key                 string
	Width, Height, Size int
	Focus               Focus
}

// samePhoto ignores the framing point, which may change while bytes are read.
func (r Record) samePhoto(other Record) bool {
	r.Focus, other.Focus = Focus{}, Focus{}
	return r == other
}

type Image struct {
	URL       string `json:"url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	SizeBytes int    `json:"size_bytes"`
	Focus     Focus  `json:"focus,omitzero"`
}
type Result struct {
	ImageRevision int64  `json:"image_revision"`
	Image         *Image `json:"image"`
}
type Theater struct {
	Provider          string `json:"provider"`
	ProviderTheaterID string `json:"provider_theater_id"`
	TheaterID         string `json:"theater_id"`
	Slug              string `json:"slug"`
	Name              string `json:"name"`
	Address           string `json:"address"`
	PostalCode        string `json:"postal_code"`
	City              string `json:"city"`
	UpcomingShowtimes int    `json:"upcoming_showtimes"`
	Result
}
type Inventory struct {
	Items          []Theater `json:"items"`
	Limit          int       `json:"limit"`
	Offset         int       `json:"offset"`
	Total          int       `json:"total"`
	ImportsEnabled bool      `json:"imports_enabled"`
}

// ListQuery reads one page, or every match when All is set without a page.
type ListQuery struct {
	Limit, Offset    int
	Search, Provider string
	All              bool
}

func (q ListQuery) Valid() bool {
	if q.All && (q.Limit != 0 || q.Offset != 0) || !q.All && (q.Limit < 1 || q.Limit > 100 || q.Offset < 0) {
		return false
	}
	if !utf8.ValidString(q.Search) || utf8.RuneCountInString(q.Search) > 1024 || strings.TrimSpace(q.Search) != q.Search || strings.ContainsFunc(q.Search, unicode.IsControl) {
		return false
	}
	return q.Provider == "" || schedule.IsSourceProvider(schedule.Provider(q.Provider))
}

// Repository commits metadata only. Save and Remove recheck membership and CAS
// under the media barrier and row lock; no transaction spans decoding or storage.
type Repository interface {
	List(context.Context, ListQuery) ([]Theater, int, error)
	Current(context.Context, Identity) (Record, error)
	CurrentImages(context.Context) (map[string]PublicImage, error)
	Save(context.Context, Identity, int64, Record) (Record, string, error)
	Remove(context.Context, Identity, int64) (Record, string, error)
	SetFocus(context.Context, Identity, int64, Focus) (Record, error)
	References(context.Context, []string) (map[string]bool, error)
}
type Service struct {
	repo     Repository
	media    *Store
	importer Importer
	logger   *slog.Logger
}

func NewService(repo Repository, media *Store, importer Importer, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(discardWriter{}, nil))
	}
	return &Service{repo: repo, media: media, importer: importer, logger: logger}
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
func result(id Identity, r Record) Result {
	out := Result{ImageRevision: r.Revision}
	if r.Key != "" {
		out.Image = &Image{URL: "/api/v1/admin/theaters/" + url.PathEscape(id.Provider) + "/" + url.PathEscape(id.ProviderTheaterID) + "/image/" + strconv.FormatInt(r.Revision, 10), Width: r.Width, Height: r.Height, SizeBytes: r.Size, Focus: r.Focus}
	}
	return out
}
func validIdentity(id Identity) bool {
	return geocoding.ValidProviderTheaterID(id.Provider, id.ProviderTheaterID)
}
func (s *Service) available() bool { return s != nil && s.repo != nil && s.media != nil }
func (s *Service) List(ctx context.Context, q ListQuery) (Inventory, error) {
	if !q.Valid() {
		return Inventory{}, ErrRequest
	}
	if !s.available() {
		return Inventory{}, ErrStorage
	}
	items, total, err := s.repo.List(ctx, q)
	if err != nil {
		return Inventory{}, err
	}
	if items == nil {
		items = []Theater{}
	}
	limit := q.Limit
	if q.All {
		limit = len(items)
	}
	return Inventory{Items: items, Limit: limit, Offset: q.Offset, Total: total, ImportsEnabled: s.importer != nil}, nil
}
func (s *Service) check(ctx context.Context, id Identity, expected int64) error {
	if !validIdentity(id) || expected < 0 || expected > MaxRevision {
		return ErrRequest
	}
	if !s.available() {
		return ErrStorage
	}
	r, err := s.repo.Current(ctx, id)
	if err != nil {
		return err
	}
	if r.Revision != expected {
		return ErrConflict
	}
	return nil
}

// UploadInput is one decoded upload request. Focus is optional.
type UploadInput struct {
	ExpectedRevision int64
	Bytes            []byte
	ContentType      string
	Focus            Focus
}

// Upload admits before HTTP parsing. The callback returns strict framing plus
// revision and bytes, allowing multipart fields in either order without spooling.
func (s *Service) Upload(ctx context.Context, id Identity, read func() (UploadInput, error)) (Result, error) {
	if !s.available() {
		return Result{}, ErrStorage
	}
	if !validIdentity(id) {
		return Result{}, ErrRequest
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := s.repo.Current(ctx, id); err != nil {
		return Result{}, err
	}
	release, err := s.media.Admit(ctx)
	if err != nil {
		return Result{}, err
	}
	defer release()
	input, err := read()
	if err != nil {
		return Result{}, err
	}
	if err = s.check(ctx, id, input.ExpectedRevision); err != nil {
		return Result{}, err
	}
	return s.normalizeAndSave(ctx, id, input)
}
func (s *Service) Import(ctx context.Context, id Identity, expected int64, raw string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := s.check(ctx, id, expected); err != nil {
		return Result{}, err
	}
	if s.importer == nil {
		return Result{}, ErrImportUnavailable
	}
	if expected == MaxRevision {
		return Result{}, ErrStorage
	}
	release, err := s.media.Admit(ctx)
	if err != nil {
		return Result{}, err
	}
	defer release()
	b, media, err := s.importer.Fetch(ctx, raw)
	if err != nil {
		return Result{}, err
	}
	return s.normalizeAndSave(ctx, id, UploadInput{ExpectedRevision: expected, Bytes: b, ContentType: media})
}
func (s *Service) normalizeAndSave(ctx context.Context, id Identity, input UploadInput) (Result, error) {
	if input.ExpectedRevision == MaxRevision {
		return Result{}, ErrStorage
	}
	photo, err := Normalize(ctx, input.Bytes, input.ContentType)
	if err != nil {
		return Result{}, err
	}
	stage, err := s.media.Stage(ctx, photo.Bytes)
	if err != nil {
		return Result{}, err
	}
	defer stage.Done()
	unlock, err := s.media.Guard(ctx)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	key, err := stage.Publish(ctx)
	if err != nil {
		return Result{}, err
	}
	r, old, err := s.repo.Save(ctx, id, input.ExpectedRevision, Record{Key: key, Width: photo.Width, Height: photo.Height, Size: len(photo.Bytes), Focus: input.Focus})
	// No destructive cleanup after a rejected or ambiguous commit.
	if err != nil {
		return Result{}, err
	}
	s.removeOld(old)
	return result(id, r), nil
}
func (s *Service) Remove(ctx context.Context, id Identity, expected int64) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := s.check(ctx, id, expected); err != nil {
		return Result{}, err
	}
	unlock, err := s.media.Guard(ctx)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	r, old, err := s.repo.Remove(ctx, id, expected)
	if err != nil {
		return Result{}, err
	}
	s.removeOld(old)
	return result(id, r), nil
}

// SetFocus stores the framing point of the current photo, or clears it with the
// zero value. The revision does not change.
func (s *Service) SetFocus(ctx context.Context, id Identity, expected int64, focus Focus) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := s.check(ctx, id, expected); err != nil {
		return Result{}, err
	}
	r, err := s.repo.SetFocus(ctx, id, expected, focus)
	if err != nil {
		return Result{}, err
	}
	return result(id, r), nil
}
func (s *Service) removeOld(key string) {
	if key != "" {
		if s.media.Remove(key) != nil {
			s.logger.Warn("cinema_image_unlink_failed")
		}
	}
}
func (s *Service) Read(ctx context.Context, id Identity, revision int64) ([]byte, error) {
	if !s.available() {
		return nil, ErrStorage
	}
	if !validIdentity(id) || revision < 1 || revision > MaxRevision {
		return nil, ErrImageNotFound
	}
	r, err := s.repo.Current(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Key == "" || r.Revision != revision {
		return nil, ErrImageNotFound
	}
	b, err := s.media.Read(ctx, r.Key, r.Width, r.Height, r.Size)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrImageNotFound
	}
	if err != nil {
		return nil, err
	}
	current, err := s.repo.Current(ctx, id)
	if err != nil {
		return nil, err
	}
	if !current.samePhoto(r) {
		return nil, ErrImageNotFound
	}
	return b, nil
}
func (s *Service) Cleanup(ctx context.Context) (SweepResult, error) {
	if !s.available() {
		return SweepResult{}, nil
	}
	return s.media.Sweep(ctx, time.Now(), s.repo.References)
}
