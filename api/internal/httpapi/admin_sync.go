package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/synccontrol"
	"messeances/api/internal/syncschedule"
)

type syncResponse struct {
	Job  *synccontrol.Status  `json:"job"`
	Runs []synccontrol.Status `json:"runs"`
	// Queue lists the launches waiting for the running sync, in order.
	Queue []syncschedule.QueueEntry `json:"queue"`
}

func (a *adminAPI) syncStatus(w http.ResponseWriter, r *http.Request) {
	if a.syncs == nil {
		writeError(w, http.StatusServiceUnavailable, "sync_unavailable", "Service de synchronisation indisponible.")
		return
	}
	// Read before the snapshot: a launch starting in between shows twice rather
	// than not at all.
	queue := a.waitingSyncs()
	snapshot, err := a.syncs.Snapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync_failed", "L'état des synchronisations n'a pas pu être chargé.")
		return
	}
	writeJSON(w, http.StatusOK, sanitizedSyncResponse(snapshot.Job, snapshot.Runs, queue))
}

func (a *adminAPI) startSync(w http.ResponseWriter, r *http.Request) {
	if a.syncs == nil {
		writeError(w, http.StatusServiceUnavailable, "sync_unavailable", "Service de synchronisation indisponible.")
		return
	}
	if !emptyAdminBody(w, r) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	queued, ok := syncQueueQuery(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	target := synccontrol.Target(chi.URLParam(r, "target"))
	if !synccontrol.ValidTarget(target) {
		writeError(w, http.StatusBadRequest, "invalid_sync_target", "Cible de synchronisation invalide.")
		return
	}
	snapshot, err := a.syncs.Snapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync_failed", "La synchronisation n'a pas pu démarrer.")
		return
	}
	status, err := a.syncs.Start(target)
	if queued && a.syncQueue != nil && errors.Is(err, synccontrol.ErrInProgress) {
		if err := a.syncQueue.EnqueueManual(syncschedule.Target(target)); err != nil {
			writeError(w, http.StatusBadGateway, "sync_failed", "La synchronisation n'a pas pu être mise en file.")
			return
		}
		writeJSON(w, http.StatusAccepted, sanitizedSyncResponse(snapshot.Job, snapshot.Runs, a.waitingSyncs()))
		return
	}
	switch {
	case errors.Is(err, synccontrol.ErrInvalidTarget):
		writeError(w, http.StatusBadRequest, "invalid_sync_target", "Cible de synchronisation invalide.")
	case errors.Is(err, synccontrol.ErrInProgress):
		writeError(w, http.StatusConflict, "sync_in_progress", "Une synchronisation est déjà en cours.")
	case err != nil:
		writeError(w, http.StatusBadGateway, "sync_failed", "La synchronisation n'a pas pu démarrer.")
	default:
		writeJSON(w, http.StatusAccepted, sanitizedSyncResponse(&status, snapshot.Runs, a.waitingSyncs()))
	}
}

// syncQueueQuery reads the optional queue flag of a launch.
func syncQueueQuery(r *http.Request) (queued, ok bool) {
	values, present := r.URL.Query()["queue"]
	if !present {
		return false, true
	}
	if len(values) != 1 || values[0] != "true" && values[0] != "false" {
		return false, false
	}
	return values[0] == "true", true
}

func (a *adminAPI) waitingSyncs() []syncschedule.QueueEntry {
	if a.syncQueue == nil {
		return []syncschedule.QueueEntry{}
	}
	return a.syncQueue.Queue()
}

func sanitizedSyncResponse(job *synccontrol.Status, runs []synccontrol.Status, queue []syncschedule.QueueEntry) syncResponse {
	var safeJob *synccontrol.Status
	if job != nil {
		status := synccontrol.SanitizeStatus(*job)
		safeJob = &status
	}
	safeRuns := make([]synccontrol.Status, len(runs))
	for i := range runs {
		safeRuns[i] = synccontrol.SanitizeStatus(runs[i])
	}
	return syncResponse{Job: safeJob, Runs: nonNilSyncRuns(safeRuns), Queue: queue}
}

func nonNilSyncRuns(runs []synccontrol.Status) []synccontrol.Status {
	if runs == nil {
		return []synccontrol.Status{}
	}
	return runs
}
