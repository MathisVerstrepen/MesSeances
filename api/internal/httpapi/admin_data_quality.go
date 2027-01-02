package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/dataquality"
	"messeances/api/internal/schedule"
)

const maxDismissalReason = 200

// DataQualityController serves the alerts on published data.
type DataQualityController interface {
	Overview(ctx context.Context, now time.Time) (dataquality.Overview, error)
	Dismiss(ctx context.Context, id int64, reason, until string, now time.Time) error
	Restore(ctx context.Context, id int64) error
}

func writeDataQualityUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "data_quality_unavailable", "Les alertes de qualité sont indisponibles.")
}

func (a *adminAPI) dataQualityAlerts(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		writeError(w, http.StatusBadRequest, "invalid_query", "Paramètres invalides.")
		return
	}
	if a.dataQuality == nil {
		writeDataQualityUnavailable(w)
		return
	}
	overview, err := a.dataQuality.Overview(r.Context(), a.now())
	if err != nil {
		a.logger.WarnContext(r.Context(), "admin_data_quality_failed", "component", "admin")
		writeDataQualityUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

type dismissalRequest struct {
	Reason string `json:"reason"`
	// Until is the last day of the dismissal, null without an end.
	Until *string `json:"until"`
}

func (a *adminAPI) dismissDataQualityAlert(w http.ResponseWriter, r *http.Request) {
	id, valid := dataQualityAlertID(r)
	var request dismissalRequest
	if !valid || decodeAdminJSON(w, r, &request) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxDismissalReason {
		writeError(w, http.StatusBadRequest, "invalid_request", "Le motif doit faire entre 1 et 200 caractères.")
		return
	}
	now, until := a.now(), ""
	if request.Until != nil {
		until = *request.Until
		day, err := schedule.ParseServiceDate(until)
		// The day is over once the next one starts.
		if err != nil || !day.AddDate(0, 0, 1).After(now) {
			writeError(w, http.StatusBadRequest, "invalid_request", "La date de fin est invalide ou passée.")
			return
		}
	}
	a.changeDataQuality(w, r, func() error { return a.dataQuality.Dismiss(r.Context(), id, reason, until, now) })
}

func (a *adminAPI) restoreDataQualityAlert(w http.ResponseWriter, r *http.Request) {
	id, valid := dataQualityAlertID(r)
	if !valid || !emptyAdminBody(w, r) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	a.changeDataQuality(w, r, func() error { return a.dataQuality.Restore(r.Context(), id) })
}

func (a *adminAPI) changeDataQuality(w http.ResponseWriter, r *http.Request, change func() error) {
	if a.dataQuality == nil {
		writeDataQualityUnavailable(w)
		return
	}
	err := change()
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, dataquality.ErrAlertNotFound):
		writeError(w, http.StatusNotFound, "alert_not_found", "Cette alerte n’est plus dans la liste.")
	default:
		a.logger.WarnContext(r.Context(), "admin_data_quality_change_failed", "component", "admin")
		writeDataQualityUnavailable(w)
	}
}

func dataQualityAlertID(r *http.Request) (int64, bool) {
	raw := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == raw && len(r.URL.Query()) == 0
}

type adminSummaryDataQuality struct {
	EvaluatedAt *time.Time `json:"evaluated_at"`
	// Open counts every open alert, Important those of the most serious checks.
	Open      int                 `json:"open"`
	Important int                 `json:"important"`
	Items     []dataquality.Alert `json:"items"`
}

// summarizeDataQuality reads the first alerts of the page, in its order.
func (a *adminAPI) summarizeDataQuality(ctx context.Context) (adminSummaryDataQuality, error) {
	if a.dataQuality == nil {
		return adminSummaryDataQuality{}, errSummaryUnavailable
	}
	overview, err := a.dataQuality.Overview(ctx, a.now())
	if err != nil {
		return adminSummaryDataQuality{}, err
	}
	important := map[string]bool{}
	for _, check := range overview.Checks {
		important[check.Key] = check.Severity == dataquality.SeverityImportant
	}
	summary := adminSummaryDataQuality{EvaluatedAt: overview.EvaluatedAt, Open: len(overview.Alerts), Items: firstItems(overview.Alerts)}
	for _, alert := range overview.Alerts {
		if important[alert.Check] {
			summary.Important++
		}
	}
	return summary, nil
}
