package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncschedule"
)

type currentSyncResponse struct {
	Job     *synccontrol.Status       `json:"job"`
	Queue   []syncschedule.QueueEntry `json:"queue"`
	Retries []syncschedule.RetryEntry `json:"retries"`
	// LatestRunID changes when a run ends, even one nobody was following.
	LatestRunID *string `json:"latest_run_id"`
}

type syncOverviewResponse struct {
	Sources []synccontrol.SourceOverview `json:"sources"`
}

type syncSourceRunsResponse struct {
	Runs []synccontrol.SourceRun `json:"runs"`
}

// syncReader answers the request itself when the runs cannot be read. Like
// GET /syncs, it depends on the sync service: without it nothing can be launched.
func (a *adminAPI) syncReader(w http.ResponseWriter) (SyncOverviewReader, bool) {
	if a.syncs == nil || a.syncOverview == nil {
		writeError(w, http.StatusServiceUnavailable, "sync_unavailable", "Service de synchronisation indisponible.")
		return nil, false
	}
	return a.syncOverview, true
}

func (a *adminAPI) currentSync(w http.ResponseWriter, r *http.Request) {
	reader, ok := a.syncReader(w)
	if !ok {
		return
	}
	response := currentSyncResponse{Queue: a.waitingSyncs(), Retries: []syncschedule.RetryEntry{}}
	if a.syncQueue != nil {
		response.Retries = a.syncQueue.Retries()
	}
	current, err := reader.CurrentRun(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync_state_failed", "L'état des synchronisations n'a pas pu être chargé.")
		return
	}
	if current.Job != nil {
		job := synccontrol.SanitizeStatus(*current.Job)
		response.Job = &job
	}
	if current.LatestRunID != "" {
		response.LatestRunID = &current.LatestRunID
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *adminAPI) syncOverviews(w http.ResponseWriter, r *http.Request) {
	reader, ok := a.syncReader(w)
	if !ok {
		return
	}
	sources, err := reader.SourceOverviews(r.Context(), a.now())
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync_state_failed", "L'état des synchronisations n'a pas pu être chargé.")
		return
	}
	writeJSON(w, http.StatusOK, syncOverviewResponse{Sources: sources})
}

func (a *adminAPI) syncSourceRuns(w http.ResponseWriter, r *http.Request) {
	reader, ok := a.syncReader(w)
	if !ok {
		return
	}
	runs, err := reader.SourceRuns(r.Context(), synccontrol.Target(chi.URLParam(r, "target")), a.now())
	switch {
	case errors.Is(err, synccontrol.ErrInvalidTarget):
		writeError(w, http.StatusBadRequest, "invalid_sync_target", "Cible de synchronisation invalide.")
	case err != nil:
		writeError(w, http.StatusBadGateway, "sync_state_failed", "Les exécutions n'ont pas pu être chargées.")
	default:
		writeJSON(w, http.StatusOK, syncSourceRunsResponse{Runs: runs})
	}
}
