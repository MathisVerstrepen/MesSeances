package ugc

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const SitemapURL = "https://www.ugc.fr/dynamique/sitemaps/frontend/sitemap.xml"
const ugcWorkerCount = 10

type Getter interface {
	Get(context.Context, Operation, string) (FetchResult, error)
	RequestCount() int
}
type SyncOptions struct {
	From     string
	CinemaID string
	Now      time.Time
}

// maxShowingsOutsideCinemaDay separates isolated typos, which are left out,
// from a changed time format, which must fail the sync.
const maxShowingsOutsideCinemaDay = 5

type SyncSummary struct {
	Scope     schedule.Scope
	Cinemas   int
	Dates     int
	Requests  int
	Showtimes int
	// Skipped counts inactive or duplicate cinemas, plus showings left out for
	// starting outside the cinema day.
	Skipped     int
	GeneratedAt time.Time
}

type datasetValidationError struct {
	message string
	cause   error
}

func (e datasetValidationError) Error() string { return e.message }
func (e datasetValidationError) Unwrap() error { return e.cause }
func (e datasetValidationError) Is(target error) bool {
	return target == schedule.ErrDatasetValidation
}

func newDatasetValidationError(message string, cause error) error {
	return datasetValidationError{message: message, cause: cause}
}

type cinemaFetchJob struct {
	requestedID string
}

type cinemaFetchResult struct {
	requestedID string
	canonicalID string
	inactive    bool
	body        []byte
}

type showingsFetchJob struct {
	requestedID string
	cinema      Cinema
	serviceDate string
	rawURL      string
}

func Sync(ctx context.Context, client Getter, options SyncOptions) (schedule.Dataset, SyncSummary, error) {
	location, err := scheduleLocation()
	if err != nil {
		return schedule.Dataset{}, SyncSummary{}, err
	}
	from, err := time.ParseInLocation("2006-01-02", options.From, location)
	if err != nil || from.Format("2006-01-02") != options.From {
		return schedule.Dataset{}, SyncSummary{}, fmt.Errorf("invalid from date")
	}
	sitemap, err := client.Get(ctx, OperationSitemap, SitemapURL)
	if err != nil {
		return schedule.Dataset{}, SyncSummary{}, err
	}
	if !matchesFinalURL(sitemap.FinalURL, SitemapURL) {
		return schedule.Dataset{}, SyncSummary{}, requestError(OperationSitemap, CategoryRedirect, 0, 0, nil)
	}
	ids, err := ParseSitemap(bytes.NewReader(sitemap.Body))
	if err != nil {
		return schedule.Dataset{}, SyncSummary{}, requestError(OperationSitemap, CategoryInvalidPayload, 0, 0, err)
	}
	selected := ids
	scope := schedule.ScopeAll
	if options.CinemaID != "" {
		found := false
		for _, id := range ids {
			if id == options.CinemaID {
				found = true
				break
			}
		}
		if !found {
			return schedule.Dataset{}, SyncSummary{}, fmt.Errorf("requested cinema is absent from sitemap")
		}
		selected = []string{options.CinemaID}
		scope = schedule.ScopeSingle
	}
	data := schedule.Dataset{SchemaVersion: schedule.SchemaVersion, Provider: schedule.ProviderUGC, Scope: scope, GeneratedAt: options.Now.UTC(), Timezone: schedule.Timezone, Window: schedule.Window{From: options.From}, Theaters: []schedule.TheaterRecord{}, Showtimes: []schedule.ShowtimeRecord{}}
	latestAdvertisedDate := ""
	skipped := 0
	seenCanonical := map[string]bool{}
	cinemaJobs := make([]cinemaFetchJob, len(selected))
	for index, id := range selected {
		cinemaJobs[index] = cinemaFetchJob{requestedID: id}
	}
	cinemaResults, err := parallel.MapOrdered(ctx, cinemaJobs, parallel.Options{Workers: ugcWorkerCount}, func(phaseCtx context.Context, job cinemaFetchJob) (cinemaFetchResult, error) {
		cinemaURL := "https://www.ugc.fr/cinema.html?id=" + url.QueryEscape(job.requestedID)
		page, requestErr := client.Get(phaseCtx, OperationCinema, cinemaURL)
		if requestErr != nil {
			return cinemaFetchResult{}, requestErr
		}
		canonicalID, inactive, finalURLErr := classifyCinemaFinalURL(page.FinalURL)
		if finalURLErr != nil {
			return cinemaFetchResult{}, requestError(OperationCinema, CategoryRedirect, 0, 0, finalURLErr)
		}
		return cinemaFetchResult{requestedID: job.requestedID, canonicalID: canonicalID, inactive: inactive, body: page.Body}, nil
	})
	if err != nil {
		return schedule.Dataset{}, SyncSummary{}, err
	}
	showingsJobs := []showingsFetchJob{}
	for _, result := range cinemaResults {
		if result.inactive {
			if scope == schedule.ScopeSingle {
				return schedule.Dataset{}, SyncSummary{}, fmt.Errorf("cinema %s is inactive: redirected to UGC cinema directory", result.requestedID)
			}
			skipped++
			continue
		}
		if seenCanonical[result.canonicalID] {
			skipped++
			continue
		}
		seenCanonical[result.canonicalID] = true
		cinema, parseErr := ParseCinema(bytes.NewReader(result.body), result.canonicalID)
		if parseErr != nil {
			return schedule.Dataset{}, SyncSummary{}, requestError(OperationCinema, CategoryInvalidPayload, 0, 0, parseErr)
		}
		included := []string{}
		for _, value := range cinema.AdvertisedDates {
			date, parseDateErr := time.ParseInLocation("2006-01-02", value, location)
			if parseDateErr != nil {
				return schedule.Dataset{}, SyncSummary{}, fmt.Errorf("invalid advertised date for cinema %s", result.requestedID)
			}
			if !date.Before(from) {
				included = append(included, value)
				if value > latestAdvertisedDate {
					latestAdvertisedDate = value
				}
			}
		}
		theater := schedule.TheaterRecord{ID: "ugc-" + result.canonicalID, ProviderID: result.canonicalID, Slug: "ugc-" + result.canonicalID, Name: cinema.Name, Address: cinema.Address, City: cinema.City, PostalCode: cinema.PostalCode, AvailableDates: included, AcceptedPasses: []string{"UGC_ILLIMITE"}}
		data.Theaters = append(data.Theaters, theater)
		for _, serviceDate := range included {
			parsed, _ := time.Parse("2006-01-02", serviceDate)
			values := url.Values{"cinemaId": []string{result.canonicalID}, "date": []string{parsed.Format("02/01/2006")}, "page": []string{"30007"}}
			showingURL := "https://www.ugc.fr/showingsCinemaAjaxAction!getShowingsForCinemaPage.action?" + values.Encode()
			showingsJobs = append(showingsJobs, showingsFetchJob{requestedID: result.requestedID, cinema: cinema, serviceDate: serviceDate, rawURL: showingURL})
		}
	}
	type showingResult struct {
		records []schedule.ShowtimeRecord
		page    showingsPage
	}
	showingsResults, err := parallel.MapOrdered(ctx, showingsJobs, parallel.Options{Workers: ugcWorkerCount}, func(phaseCtx context.Context, job showingsFetchJob) (showingResult, error) {
		showingPage, requestErr := client.Get(phaseCtx, OperationShowings, job.rawURL)
		if requestErr != nil {
			return showingResult{}, requestErr
		}
		if !matchesFinalURL(showingPage.FinalURL, job.rawURL) {
			return showingResult{}, requestError(OperationShowings, CategoryRedirect, 0, 0, nil)
		}
		records, page, parseErr := parseShowings(bytes.NewReader(showingPage.Body), job.cinema, job.serviceDate)
		if parseErr != nil {
			return showingResult{}, requestError(OperationShowings, CategoryInvalidPayload, 0, 0, parseErr)
		}
		return showingResult{records, page}, nil
	})
	if err != nil {
		return schedule.Dataset{}, SyncSummary{}, err
	}
	outsideDay := 0
	for i, result := range showingsResults {
		outsideDay += result.page.outsideDay
		data.Showtimes = append(data.Showtimes, result.records...)
		status, basis := schedule.CoverageComplete, schedule.CoverageDateResponse
		if !result.page.complete {
			status, basis = schedule.CoverageUnknown, schedule.CoverageAcceptedOmission
		}
		job := showingsJobs[i]
		data.Coverage = append(data.Coverage, schedule.PublicationCoverage{TheaterID: "ugc-" + job.cinema.ProviderID, ServiceDate: job.serviceDate, Status: status, Basis: basis})
	}
	if outsideDay > maxShowingsOutsideCinemaDay {
		return schedule.Dataset{}, SyncSummary{}, requestError(OperationShowings, CategoryInvalidPayload, 0, 0, showingsParseFailure(ParseReasonShowingOutsideCinemaDay, "too many showings outside cinema day"))
	}
	skipped += outsideDay
	if len(data.Theaters) == 0 {
		return schedule.Dataset{}, SyncSummary{}, newDatasetValidationError("sync produced no active cinemas", nil)
	}
	if len(data.Showtimes) == 0 {
		return schedule.Dataset{}, SyncSummary{}, newDatasetValidationError("sync produced no showtimes", nil)
	}
	data.Window.Through = latestAdvertisedDate
	if err := schedule.ValidateDataset(data, scope == schedule.ScopeAll); err != nil {
		return schedule.Dataset{}, SyncSummary{}, newDatasetValidationError("validate synchronized dataset: "+err.Error(), err)
	}
	summary := SyncSummary{Scope: scope, Cinemas: len(data.Theaters), Dates: len(showingsJobs), Requests: client.RequestCount(), Showtimes: len(data.Showtimes), Skipped: skipped, GeneratedAt: data.GeneratedAt}
	return data, summary, nil
}

func classifyCinemaFinalURL(raw string) (string, bool, error) {
	parsed, err := parseFinalURL(raw)
	if err != nil {
		return "", false, err
	}
	if parsed.Scheme != "https" || parsed.Host != "www.ugc.fr" {
		return "", false, fmt.Errorf("unexpected cinema authority")
	}
	if parsed.Path == "/cinema.html" && parsed.EscapedPath() == "/cinema.html" {
		canonicalID, queryErr := canonicalPositiveIDQuery(parsed)
		if queryErr != nil {
			return "", false, queryErr
		}
		return canonicalID, false, nil
	}
	if parsed.Path != "/cinemas.html" || parsed.EscapedPath() != "/cinemas.html" {
		return "", false, fmt.Errorf("unexpected cinema path")
	}
	if parsed.RawQuery == "" {
		return "", true, nil
	}
	if _, queryErr := canonicalPositiveIDQuery(parsed); queryErr != nil {
		return "", false, fmt.Errorf("unexpected cinema directory query")
	}
	return "", true, nil
}

func canonicalPositiveIDQuery(parsed *url.URL) (string, error) {
	values, err := url.ParseQuery(parsed.RawQuery)
	if err != nil || len(values) != 1 || len(values["id"]) != 1 {
		return "", fmt.Errorf("unexpected cinema query")
	}
	id := values["id"][0]
	number, err := strconv.ParseUint(id, 10, 64)
	if err != nil || number == 0 || strconv.FormatUint(number, 10) != id || parsed.RawQuery != "id="+id {
		return "", fmt.Errorf("unexpected cinema query")
	}
	return id, nil
}

func matchesFinalURL(raw string, expected string) bool {
	actual, err := parseFinalURL(raw)
	if err != nil {
		return false
	}
	want, err := parseFinalURL(expected)
	return err == nil && actual.Path == want.Path && actual.RawQuery == want.RawQuery
}

func parseFinalURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || !isAllowedUGCURL(parsed) || parsed.Fragment != "" || parsed.Opaque != "" || parsed.ForceQuery {
		return nil, fmt.Errorf("invalid final URL")
	}
	return parsed, nil
}
