package cotecine

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const (
	// bookingBudget bounds the time spent on booking pages in one
	// synchronization.
	bookingBudget = 5 * time.Minute
	// maxBookingFailures is the number of booking pages in a row whose failure
	// ends the search: the sites are refusing or down.
	maxBookingFailures = 10

	// A booking page announces when the session ends, which includes the time a
	// cinema gives its trailers and advertisements: always the same one, from 0
	// to 20 minutes. Films whose length is known tell it, out of
	// gapSamples pages at most; it is trusted when at least minGapSamples were
	// read and half of them agree within a minute.
	gapSamples    = 8
	minGapSamples = 3
	maxGap        = 40
)

var pageClock = regexp.MustCompile(`([0-9]{1,2})h([0-9]{2})?`)

// bookingJob is a film and its latest bookable session at a cinema, the least
// likely to be closed.
type bookingJob struct {
	movie   string
	source  int
	booking string
	start   time.Time
}

// bookingDetails is what a booking page says about its film.
type bookingDetails struct {
	poster string
	// length is the announced length of the session, in minutes, or 0.
	length int
}

// addBookingDetails completes the films without poster or runtime: ticketing
// funnels list neither, but their booking pages show the poster and the end of
// the session. What is already known is reused, so a film usually costs one
// request, the first time it is seen. Both are optional: a page that cannot be
// read is counted and tried again at the next synchronization.
func addBookingDetails(ctx context.Context, getter Getter, options SyncOptions, programmes []programme, builder *schedule.DatasetBuilder) (int, error) {
	// Runtimes the programme pages give: they measure a cinema's gap as well.
	reference := map[string]int{}
	untimed := map[string]bool{}
	missingPoster := map[string]bool{}
	for _, id := range builder.MovieIDs() {
		movie := builder.Movie(id)
		reference[id], untimed[id] = movie.RuntimeMinutes, movie.RuntimeMinutes == 0
		missingPoster[id] = movie.PosterURL == ""
	}
	setPoster := func(id, poster string) {
		if missingPoster[id] && schedule.ValidCotecinePosterURL(poster) {
			movie := builder.Movie(id)
			movie.PosterURL = poster
			builder.UpdateMovie(movie)
			missingPoster[id] = false
		}
	}
	setRuntime := func(id string, minutes int) {
		if untimed[id] && minutes > 0 {
			movie := builder.Movie(id)
			movie.RuntimeMinutes = minutes
			builder.UpdateMovie(movie)
			untimed[id] = false
		}
	}
	if options.StoredPosters != nil {
		stored, err := options.StoredPosters(ctx)
		if err != nil {
			return 0, err
		}
		for id := range missingPoster {
			setPoster(id, stored[id])
		}
	}
	if options.KnownRuntimes != nil {
		known, err := options.KnownRuntimes(ctx)
		if err != nil {
			return 0, err
		}
		for id := range untimed {
			k := known[id]
			setRuntime(id, k.Source)
			if k.Settled {
				// A runtime found now would question the decision.
				untimed[id] = false
			}
			if reference[id] == 0 {
				reference[id] = k.Reference
			}
		}
	}

	sessions := make([]map[string]bookingJob, len(programmes))
	latest := map[string]bookingJob{}
	for i, p := range programmes {
		sessions[i] = map[string]bookingJob{}
		for _, x := range p.sessions {
			if x.booking == "" || !x.start.After(options.Now) {
				continue
			}
			job := bookingJob{movie: x.movie, source: i, booking: x.booking, start: x.start}
			if x.start.After(sessions[i][x.movie].start) {
				sessions[i][x.movie] = job
			}
			if x.start.After(latest[x.movie].start) {
				latest[x.movie] = job
			}
		}
	}
	var jobs []bookingJob
	for id, job := range latest {
		if missingPoster[id] || untimed[id] {
			jobs = append(jobs, job)
		}
	}
	if len(jobs) == 0 {
		return 0, nil
	}
	slices.SortFunc(jobs, compareJobs)

	budget, cancel := context.WithTimeout(ctx, bookingBudget)
	defer cancel()
	var consecutive atomic.Int32
	read := func(jobs []bookingJob) ([]bookingDetails, int, error) {
		var failures atomic.Int32
		details, err := parallel.MapOrdered(ctx, jobs, parallel.Options{Workers: workers}, func(_ context.Context, job bookingJob) (bookingDetails, error) {
			if budget.Err() != nil || consecutive.Load() >= maxBookingFailures {
				failures.Add(1)
				return bookingDetails{}, nil
			}
			source := options.Sources[job.source]
			body, err := getter.Booking(budget, source.Website, job.booking)
			if err != nil {
				failures.Add(1)
				consecutive.Add(1)
				return bookingDetails{}, nil
			}
			consecutive.Store(0)
			d := parseBooking(body, source, job.start)
			if missingPoster[job.movie] && strings.HasPrefix(d.poster, "https://"+posterHost+"/") && getter.Poster(budget, d.poster) != nil {
				d.poster = ""
			}
			return d, nil
		})
		return details, int(failures.Load()), err
	}
	details, failures, err := read(jobs)
	if err != nil {
		return 0, err
	}

	// Sessions whose length is known, by cinema, then the films to deduce.
	lengths := make([]map[string]int, len(programmes))
	for i := range lengths {
		lengths[i] = map[string]int{}
	}
	pending := map[int][]int{}
	for n, d := range details {
		job := jobs[n]
		setPoster(job.movie, d.poster)
		switch {
		case d.length == 0:
		case untimed[job.movie]:
			pending[job.source] = append(pending[job.source], n)
		case reference[job.movie] > 0:
			lengths[job.source][job.movie] = d.length
		}
	}
	var samples []bookingJob
	for source := range pending {
		var known []bookingJob
		for id, job := range sessions[source] {
			if _, done := lengths[source][id]; !done && reference[id] > 0 {
				known = append(known, job)
			}
		}
		slices.SortFunc(known, compareJobs)
		samples = append(samples, known[:min(len(known), max(0, gapSamples-len(lengths[source])))]...)
	}
	slices.SortFunc(samples, compareJobs)
	sampled, _, err := read(samples)
	if err != nil {
		return 0, err
	}
	for n, d := range sampled {
		if d.length > 0 {
			lengths[samples[n].source][samples[n].movie] = d.length
		}
	}
	for source, films := range pending {
		var gaps []int
		for id, length := range lengths[source] {
			gaps = append(gaps, length-reference[id])
		}
		gap, ok := usualGap(gaps)
		if !ok {
			continue
		}
		for _, n := range films {
			setRuntime(jobs[n].movie, details[n].length-gap)
		}
	}
	return failures, ctx.Err()
}

func compareJobs(a, b bookingJob) int {
	if a.source != b.source {
		return a.source - b.source
	}
	return strings.Compare(a.movie, b.movie)
}

// usualGap returns the most frequent gap when enough samples support it.
func usualGap(gaps []int) (int, bool) {
	if len(gaps) < minGapSamples {
		return 0, false
	}
	slices.Sort(gaps)
	best, exact, near := 0, 0, 0
	for _, gap := range slices.Compact(slices.Clone(gaps)) {
		same, similar := 0, 0
		for _, other := range gaps {
			if other == gap {
				same++
			}
			if other >= gap-1 && other <= gap+1 {
				similar++
			}
		}
		if similar > near || similar == near && same > exact {
			best, exact, near = gap, same, similar
		}
	}
	return best, near >= 2 && 2*near >= len(gaps) && best >= 0 && best <= maxGap
}

// parseBooking reads the film details of a booking page of src for the session
// starting at start. Unreadable details are left empty.
func parseBooking(body []byte, src Source, start time.Time) bookingDetails {
	doc, _, err := readPage(body, src)
	if err != nil {
		return bookingDetails{}
	}
	return bookingDetails{poster: bookingPoster(doc), length: bookingLength(doc, start)}
}

func bookingPoster(doc *html.Node) string {
	images := nodes(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "img" && hasClass(n, "affiche")
	})
	if len(images) != 1 {
		return ""
	}
	return posterURL(attr(images[0], "src"))
}

// bookingLength is the time between the start and the announced end of the
// session ("fin prévue à 22h00"), or 0. Both are wall clocks.
func bookingLength(doc *html.Node, start time.Time) int {
	begin, ok := onlyClock(doc, "s_heure")
	if !ok || begin != start.Hour()*60+start.Minute() {
		return 0
	}
	end, ok := onlyClock(doc, "s_fin")
	if !ok {
		return 0
	}
	const day = 24 * 60
	return (end - begin + day) % day
}

// onlyClock reads the minutes since midnight of the only element with class.
func onlyClock(doc *html.Node, class string) (int, bool) {
	elements := byClass(doc, class)
	if len(elements) != 1 {
		return 0, false
	}
	m := pageClock.FindStringSubmatch(nodeText(elements[0]))
	if m == nil {
		return 0, false
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2]) // "20h" has none
	return hour*60 + minute, hour < 24 && minute < 60
}

// posterURL keeps the full-size version of an accepted poster, or "".
func posterURL(raw string) string {
	raw = posterResize.ReplaceAllString(raw, "${1}/")
	if !schedule.ValidCotecinePosterURL(raw) {
		return ""
	}
	return raw
}
