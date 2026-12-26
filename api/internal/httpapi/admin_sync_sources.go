package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/schedule"
	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncsource"
)

// SyncSourceController lists and toggles the cinemas configured for generic
// platform connectors.
type SyncSourceController interface {
	List(context.Context) ([]syncsource.AdminSource, error)
	SetEnabled(context.Context, schedule.Provider, string, bool) (syncsource.AdminSource, error)
	SetAllEnabled(context.Context, schedule.Provider, bool) (int64, error)
	SetListEnabled(context.Context, []syncsource.Ref, bool) (int64, error)
	Theaters(ctx context.Context, now time.Time, today string) ([]syncsource.Theater, error)
	DailyShowtimes(ctx context.Context, today string) (*syncsource.DailyShowtimes, error)
}

// SyncConnectorHistoryReader reads the last runs of the connectors.
type SyncConnectorHistoryReader interface {
	ConnectorHistories(ctx context.Context, targets []synccontrol.Target, since time.Time) (map[synccontrol.Target]synccontrol.ConnectorHistory, error)
}

const (
	// maxSyncSourceList bounds a listed change; its body stays under
	// maxSyncSourceBody with the longest keys in use.
	maxSyncSourceList = 5000
	maxSyncSourceBody = 1 << 20
)

var syncSourceKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type syncSourceItem struct {
	Provider  schedule.Provider `json:"provider"`
	Key       string            `json:"key"`
	Name      string            `json:"name"`
	Website   string            `json:"website,omitempty"`
	CNCID     string            `json:"cnc_id,omitempty"`
	Enabled   bool              `json:"enabled"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	// City, Address and Theater are listed only: a change returns the source
	// alone.
	*syncSourceCity
	Address string             `json:"address,omitempty"`
	Theater *syncSourceTheater `json:"theater,omitempty"`
}

type syncSourceCity struct {
	Name string `json:"city"`
	Slug string `json:"city_slug"`
}

// syncSourceTheater is the published cinema of a source.
type syncSourceTheater struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	UpcomingShowtimes int     `json:"upcoming_showtimes"`
	FirstUpcomingDate *string `json:"first_upcoming_date"`
	LastUpcomingDate  *string `json:"last_upcoming_date"`
	LastPastDate      *string `json:"last_past_date"`
}

// syncChainTheater is a published cinema that no sync source configures.
type syncChainTheater struct {
	Provider schedule.Provider `json:"provider"`
	syncSourceCity
	Address string            `json:"address"`
	Theater syncSourceTheater `json:"theater"`
}

type syncConnectorItem struct {
	Provider              schedule.Provider      `json:"provider"`
	LastRunAt             *time.Time             `json:"last_run_at"`
	LastSuccessAt         *time.Time             `json:"last_success_at"`
	MedianDurationSeconds *int64                 `json:"median_duration_seconds"`
	Failures              []syncConnectorFailure `json:"failures"`
}

type syncConnectorFailure struct {
	StartedAt  time.Time               `json:"started_at"`
	ErrorCode  synccontrol.FailureCode `json:"error_code"`
	SourceKey  string                  `json:"source_key,omitempty"`
	Operation  string                  `json:"operation,omitempty"`
	Category   string                  `json:"category,omitempty"`
	HTTPStatus int                     `json:"http_status,omitempty"`
	Detail     string                  `json:"detail,omitempty"`
}

type syncSourcesResponse struct {
	Sources []syncSourceItem `json:"sources"`
	// Today is the current service date of Theater dates.
	Today      string              `json:"today"`
	Chains     []syncChainTheater  `json:"chains"`
	Connectors []syncConnectorItem `json:"connectors"`
}

type syncSourceShowtimesResponse struct {
	From     string           `json:"from"`
	Today    string           `json:"today"`
	Through  string           `json:"through"`
	Theaters map[string][]int `json:"theaters"`
}

type setSyncSourceRequest struct {
	Enabled *bool `json:"enabled"`
}

type setSyncSourcesRequest struct {
	Provider schedule.Provider `json:"provider"`
	Sources  *[]syncSourceRef  `json:"sources"`
	Enabled  *bool             `json:"enabled"`
}

type syncSourceRef struct {
	Provider schedule.Provider `json:"provider"`
	Key      string            `json:"key"`
}

type setSyncSourcesResponse struct {
	Updated int64 `json:"updated"`
}

func toSyncSourceItem(source syncsource.AdminSource) syncSourceItem {
	return syncSourceItem{Provider: source.Provider, Key: source.Key, Name: source.Name, Website: source.Website, CNCID: source.CNCID, Enabled: source.Enabled, CreatedAt: source.CreatedAt.UTC(), UpdatedAt: source.UpdatedAt.UTC()}
}

func (a *adminAPI) syncSources(w http.ResponseWriter, r *http.Request) {
	if a.syncSourceStore == nil {
		writeSyncSourceUnavailable(w)
		return
	}
	response, err := a.readSyncSources(r.Context())
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *adminAPI) readSyncSources(ctx context.Context) (syncSourcesResponse, error) {
	now, today, err := a.serviceDay()
	if err != nil {
		return syncSourcesResponse{}, err
	}
	sources, err := a.syncSourceStore.List(ctx)
	if err != nil {
		return syncSourcesResponse{}, err
	}
	theaters, err := a.syncSourceStore.Theaters(ctx, now, today)
	if err != nil {
		return syncSourcesResponse{}, err
	}
	response := syncSourcesResponse{Sources: make([]syncSourceItem, len(sources)), Today: today, Chains: []syncChainTheater{}}
	published := make(map[string]syncsource.Theater, len(theaters))
	for _, theater := range theaters {
		published[theater.ID] = theater
	}
	// One identity per city for sources and chains: spellings differ.
	cities := make([]schedule.TheaterRecord, len(sources), len(sources)+len(theaters))
	providers := []schedule.Provider{}
	for i, source := range sources {
		item := toSyncSourceItem(source)
		place := source.Place()
		if theater, ok := published[string(source.Provider)+"-"+source.Key]; ok {
			item.Theater = toSyncSourceTheater(theater)
			place = syncsource.Place{Address: theater.Address, PostalCode: theater.PostalCode, City: theater.City}
		}
		item.Address = place.String()
		response.Sources[i] = item
		cities[i].City = place.City
		if !slices.Contains(providers, source.Provider) {
			providers = append(providers, source.Provider)
		}
	}
	for _, theater := range theaters {
		// A cinema of a connector that lost its source leaves at the next sync.
		if slices.Contains(providers, theater.Provider) {
			continue
		}
		place := syncsource.Place{Address: theater.Address, PostalCode: theater.PostalCode, City: theater.City}
		response.Chains = append(response.Chains, syncChainTheater{Provider: theater.Provider, Address: place.String(), Theater: *toSyncSourceTheater(theater)})
		cities = append(cities, schedule.TheaterRecord{City: theater.City})
	}
	for i, city := range schedule.TheaterCityIdentities(cities) {
		if i < len(sources) {
			response.Sources[i].syncSourceCity = &syncSourceCity{Name: city.Name, Slug: city.Slug}
		} else {
			response.Chains[i-len(sources)].syncSourceCity = syncSourceCity{Name: city.Name, Slug: city.Slug}
		}
	}
	response.Connectors, err = a.readSyncConnectors(ctx, providers, now)
	return response, err
}

func (a *adminAPI) readSyncConnectors(ctx context.Context, providers []schedule.Provider, now time.Time) ([]syncConnectorItem, error) {
	items := make([]syncConnectorItem, len(providers))
	targets := make([]synccontrol.Target, len(providers))
	for i, provider := range providers {
		items[i] = syncConnectorItem{Provider: provider, Failures: []syncConnectorFailure{}}
		targets[i] = synccontrol.Target(provider)
	}
	if a.syncConnectors == nil {
		return items, nil
	}
	histories, err := a.syncConnectors.ConnectorHistories(ctx, targets, now.Add(-syncScheduleDurationPeriod))
	if err != nil {
		return nil, err
	}
	for i, target := range targets {
		history := histories[target]
		items[i].LastRunAt, items[i].LastSuccessAt = history.LastRunAt, history.LastSuccessAt
		items[i].MedianDurationSeconds = roundedSeconds(history.MedianDuration)
		for _, failure := range history.Failures {
			items[i].Failures = append(items[i].Failures, syncConnectorFailure(failure))
		}
	}
	return items, nil
}

func toSyncSourceTheater(theater syncsource.Theater) *syncSourceTheater {
	return &syncSourceTheater{
		ID: theater.ID, Name: theater.Name, UpcomingShowtimes: theater.Upcoming,
		FirstUpcomingDate: dateOnly(theater.FirstDate), LastUpcomingDate: dateOnly(theater.LastDate), LastPastDate: dateOnly(theater.LastPastDate),
	}
}

func dateOnly(date *time.Time) *string {
	if date == nil {
		return nil
	}
	value := date.Format(time.DateOnly)
	return &value
}

// serviceDay returns the current time and its date in the schedule timezone.
func (a *adminAPI) serviceDay() (time.Time, string, error) {
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return time.Time{}, "", err
	}
	now := a.now()
	return now, now.In(location).Format(time.DateOnly), nil
}

// syncSourceShowtimes counts the daily showtimes apart from the list, which
// must not wait for them.
func (a *adminAPI) syncSourceShowtimes(w http.ResponseWriter, r *http.Request) {
	if a.syncSourceStore == nil {
		writeSyncSourceUnavailable(w)
		return
	}
	_, today, err := a.serviceDay()
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	days, err := a.syncSourceStore.DailyShowtimes(r.Context(), today)
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	first, err := time.Parse(time.DateOnly, days.Today)
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	writeJSON(w, http.StatusOK, syncSourceShowtimesResponse{
		From: first.AddDate(0, 0, -syncsource.PastDays).Format(time.DateOnly), Today: days.Today,
		Through: first.AddDate(0, 0, syncsource.FutureDays-1).Format(time.DateOnly), Theaters: days.Counts,
	})
}

func (a *adminAPI) setSyncSource(w http.ResponseWriter, r *http.Request) {
	if a.syncSourceStore == nil {
		writeSyncSourceUnavailable(w)
		return
	}
	provider := schedule.Provider(chi.URLParam(r, "provider"))
	key := chi.URLParam(r, "key")
	var request setSyncSourceRequest
	if !schedule.IsSourceProvider(provider) || !syncSourceKey.MatchString(key) || decodeAdminJSON(w, r, &request) != nil || request.Enabled == nil {
		writeInvalidSyncSource(w)
		return
	}
	source, err := a.syncSourceStore.SetEnabled(r.Context(), provider, key, *request.Enabled)
	if errors.Is(err, syncsource.ErrNotFound) {
		writeError(w, http.StatusNotFound, "sync_source_not_found", "Cinéma source introuvable.")
		return
	}
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	writeJSON(w, http.StatusOK, toSyncSourceItem(source))
}

// setSyncSources enables or disables the listed sources, every source of one
// provider, or of all providers when neither is given.
func (a *adminAPI) setSyncSources(w http.ResponseWriter, r *http.Request) {
	if a.syncSourceStore == nil {
		writeSyncSourceUnavailable(w)
		return
	}
	var request setSyncSourcesRequest
	if decodeAdminJSONLimit(w, r, &request, maxSyncSourceBody) != nil || request.Enabled == nil || request.Provider != "" && !schedule.IsSourceProvider(request.Provider) {
		writeInvalidSyncSource(w)
		return
	}
	if request.Sources != nil {
		a.setListedSyncSources(w, r, request)
		return
	}
	updated, err := a.syncSourceStore.SetAllEnabled(r.Context(), request.Provider, *request.Enabled)
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	writeJSON(w, http.StatusOK, setSyncSourcesResponse{Updated: updated})
}

func (a *adminAPI) setListedSyncSources(w http.ResponseWriter, r *http.Request, request setSyncSourcesRequest) {
	listed := *request.Sources
	refs := make([]syncsource.Ref, len(listed))
	valid := request.Provider == "" && len(listed) > 0 && len(listed) <= maxSyncSourceList
	for i, source := range listed {
		valid = valid && schedule.IsSourceProvider(source.Provider) && syncSourceKey.MatchString(source.Key)
		refs[i] = syncsource.Ref(source)
	}
	if !valid {
		writeInvalidSyncSource(w)
		return
	}
	updated, err := a.syncSourceStore.SetListEnabled(r.Context(), refs, *request.Enabled)
	if errors.Is(err, syncsource.ErrNotFound) {
		writeError(w, http.StatusNotFound, "sync_source_not_found", "Cinéma source introuvable.")
		return
	}
	if err != nil {
		writeSyncSourceFailure(w)
		return
	}
	writeJSON(w, http.StatusOK, setSyncSourcesResponse{Updated: updated})
}

func writeInvalidSyncSource(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_sync_source", "Requête de cinéma source invalide.")
}

func writeSyncSourceUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "sync_source_unavailable", "Gestion des cinémas sources indisponible.")
}

func writeSyncSourceFailure(w http.ResponseWriter) {
	writeError(w, http.StatusBadGateway, "sync_source_failed", "La mise à jour des cinémas sources a échoué.")
}
