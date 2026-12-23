package cotecine

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const (
	// posterBudget bounds the booking pages read for posters in one
	// synchronization.
	posterBudget = 5 * time.Minute
	// maxPosterFailures is the number of booking pages in a row whose failure
	// ends the search: the sites are refusing or down.
	maxPosterFailures = 10
)

// posterJob is a film without poster and its latest bookable session, the
// least likely to be closed.
type posterJob struct {
	movie   string
	source  Source
	booking string
	start   time.Time
}

// addPosters completes the films without poster: ticketing funnels list none,
// but show the film's on its booking pages. A poster already stored is reused,
// so a film costs one request the first time it is seen. Posters are optional:
// a page that cannot be read is counted and tried again at the next
// synchronization.
func addPosters(ctx context.Context, getter Getter, options SyncOptions, programmes []programme, builder *schedule.DatasetBuilder) (int, error) {
	jobs := map[string]posterJob{}
	for i, p := range programmes {
		for _, x := range p.sessions {
			if builder.Movie(x.movie).PosterURL != "" || x.booking == "" || !x.start.After(options.Now) || !x.start.After(jobs[x.movie].start) {
				continue
			}
			jobs[x.movie] = posterJob{movie: x.movie, source: options.Sources[i], booking: x.booking, start: x.start}
		}
	}
	if len(jobs) == 0 {
		return 0, nil
	}
	set := func(id, poster string) bool {
		if !schedule.ValidCotecinePosterURL(poster) {
			return false
		}
		movie := builder.Movie(id)
		movie.PosterURL = poster
		builder.UpdateMovie(movie)
		return true
	}
	if options.StoredPosters != nil {
		stored, err := options.StoredPosters(ctx)
		if err != nil {
			return 0, err
		}
		for id := range jobs {
			if set(id, stored[id]) {
				delete(jobs, id)
			}
		}
	}
	pending := make([]posterJob, 0, len(jobs))
	for _, job := range jobs {
		pending = append(pending, job)
	}
	slices.SortFunc(pending, func(a, b posterJob) int { return strings.Compare(a.movie, b.movie) })

	budget, cancel := context.WithTimeout(ctx, posterBudget)
	defer cancel()
	var failures, consecutive atomic.Int32
	posters, err := parallel.MapOrdered(ctx, pending, parallel.Options{Workers: workers}, func(_ context.Context, job posterJob) (string, error) {
		if budget.Err() != nil || consecutive.Load() >= maxPosterFailures {
			failures.Add(1)
			return "", nil
		}
		body, err := getter.Booking(budget, job.source.Website, job.booking)
		if err != nil {
			failures.Add(1)
			consecutive.Add(1)
			return "", nil
		}
		consecutive.Store(0)
		poster := parseBookingPoster(body, job.source)
		if strings.HasPrefix(poster, "https://"+posterHost+"/") && getter.Poster(budget, poster) != nil {
			return "", nil
		}
		return poster, nil
	})
	if err != nil {
		return 0, err
	}
	for i, poster := range posters {
		set(pending[i].movie, poster)
	}
	return int(failures.Load()), ctx.Err()
}

// parseBookingPoster reads the film poster of a booking page of src, or "".
func parseBookingPoster(body []byte, src Source) string {
	doc, _, err := readPage(body, src)
	if err != nil {
		return ""
	}
	images := nodes(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "img" && hasClass(n, "affiche")
	})
	if len(images) != 1 {
		return ""
	}
	return posterURL(attr(images[0], "src"))
}

// posterURL keeps the full-size version of an accepted poster, or "".
func posterURL(raw string) string {
	raw = posterResize.ReplaceAllString(raw, "${1}/")
	if !schedule.ValidCotecinePosterURL(raw) {
		return ""
	}
	return raw
}
