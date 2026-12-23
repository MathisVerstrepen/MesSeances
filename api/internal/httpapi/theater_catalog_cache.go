package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"weak"

	"github.com/andybalholm/brotli"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/schedule"
)

// TheaterCatalogCache keeps the unfiltered theater catalog encoded and
// compressed once per immutable schedule snapshot and photo metadata set.
// Photo metadata is still read on every request, so a photo change or removal
// is served immediately; only the encoding work is reused.
type TheaterCatalogCache struct {
	building sync.Mutex
	// Newest first. The previous entry keeps serving the published snapshot
	// while Prepare encodes the next one.
	entries atomic.Pointer[[2]*theaterCatalogEntry]
}

type theaterCatalogEntry struct {
	// Weak: an entry must not keep a replaced schedule in memory.
	view   weak.Pointer[schedule.SnapshotView]
	images map[string]cinemaimage.PublicImage
	// tag identifies the JSON body; each encoding derives its own strong ETag.
	tag                    string
	identity, gzip, brotli []byte
}

// Prepare encodes the catalog of a snapshot about to be published, so that no
// request waits for its compression. Without it, or after a photo change, the
// first request builds the entry.
func (c *TheaterCatalogCache) Prepare(ctx context.Context, service *schedule.Service, controller PublicTheaterImageController, view *schedule.SnapshotView) error {
	images, err := readTheaterImages(ctx, controller)
	if err != nil {
		return err
	}
	_, err = c.entry(view, images, func() []publicTheaterCatalogItem {
		return withTheaterImages(service.TheatersIn(view, schedule.TheaterCatalogQuery{}), images)
	})
	return err
}

func (c *TheaterCatalogCache) entry(view *schedule.SnapshotView, images map[string]cinemaimage.PublicImage, items func() []publicTheaterCatalogItem) (*theaterCatalogEntry, error) {
	if entry := c.find(view, images); entry != nil {
		return entry, nil
	}
	// Concurrent misses wait for one build instead of each compressing the catalog.
	c.building.Lock()
	defer c.building.Unlock()
	if entry := c.find(view, images); entry != nil {
		return entry, nil
	}
	var latest *theaterCatalogEntry
	if entries := c.entries.Load(); entries != nil {
		latest = entries[0]
	}
	entry, err := buildTheaterCatalogEntry(view, images, items(), latest)
	if err != nil {
		return nil, err
	}
	c.entries.Store(&[2]*theaterCatalogEntry{entry, latest})
	return entry, nil
}

func (c *TheaterCatalogCache) find(view *schedule.SnapshotView, images map[string]cinemaimage.PublicImage) *theaterCatalogEntry {
	entries := c.entries.Load()
	if entries == nil {
		return nil
	}
	for _, entry := range entries {
		if entry != nil && entry.view == weak.Make(view) && maps.Equal(entry.images, images) {
			return entry
		}
	}
	return nil
}

// buildTheaterCatalogEntry takes the compressed bodies of previous when the
// catalog is the same: most reloads only bring film metadata.
func buildTheaterCatalogEntry(view *schedule.SnapshotView, images map[string]cinemaimage.PublicImage, items []publicTheaterCatalogItem, previous *theaterCatalogEntry) (*theaterCatalogEntry, error) {
	body, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	// Match json.Encoder output used by writeJSON.
	body = append(body, '\n')
	sum := sha256.Sum256(body)
	entry := &theaterCatalogEntry{view: weak.Make(view), images: maps.Clone(images), tag: base64.RawURLEncoding.EncodeToString(sum[:18]), identity: body}
	if previous != nil && bytes.Equal(previous.identity, body) {
		entry.identity, entry.gzip, entry.brotli = previous.identity, previous.gzip, previous.brotli
		return entry, nil
	}
	var compressed bytes.Buffer
	gz, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gz.Write(body); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	entry.gzip = compressed.Bytes()
	// Quality 10 is about 2% larger than 11 on the production catalog but four
	// times faster; the pure-Go zstd encoder compresses this JSON worse than gzip.
	var brotliBody bytes.Buffer
	br := brotli.NewWriterLevel(&brotliBody, 10)
	if _, err := br.Write(body); err != nil {
		return nil, err
	}
	if err := br.Close(); err != nil {
		return nil, err
	}
	entry.brotli = brotliBody.Bytes()
	return entry, nil
}

// theaterCatalogCacheControl lets browsers reuse the catalog for five minutes
// without revalidating. Every page load reads it before the first
// personalized request; theaters and their dates change only with a sync.
const theaterCatalogCacheControl = "max-age=300"

// write serves the representation the client accepts, or 304 when its cached
// copy is still current.
func (e *theaterCatalogEntry) write(w http.ResponseWriter, r *http.Request) {
	encoding := negotiateCatalogEncoding(r.Header.Values("Accept-Encoding"))
	body, etag := e.identity, `"`+e.tag+`"`
	switch encoding {
	case "br":
		body, etag = e.brotli, `"`+e.tag+`-br"`
	case "gzip":
		body, etag = e.gzip, `"`+e.tag+`-gzip"`
	}
	header := w.Header()
	header.Set("Cache-Control", theaterCatalogCacheControl)
	header.Add("Vary", "Accept-Encoding")
	header.Set("ETag", etag)
	if catalogTagMatches(r.Header.Values("If-None-Match"), e.tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if encoding != "" {
		header.Set("Content-Encoding", encoding)
	}
	header.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// negotiateCatalogEncoding prefers brotli, then gzip, among codings the client
// lists explicitly with a non-zero quality.
func negotiateCatalogEncoding(values []string) string {
	accepted := map[string]bool{}
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			coding, params, _ := strings.Cut(part, ";")
			coding = strings.ToLower(strings.TrimSpace(coding))
			quality := 1.0
			for param := range strings.SplitSeq(params, ";") {
				name, raw, ok := strings.Cut(param, "=")
				if ok && strings.EqualFold(strings.TrimSpace(name), "q") {
					parsed, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
					if err != nil {
						parsed = 0
					}
					quality = parsed
				}
			}
			accepted[coding] = quality > 0
		}
	}
	for _, coding := range []string{"br", "gzip"} {
		if accepted[coding] {
			return coding
		}
	}
	return ""
}

// catalogTagMatches applies the weak comparison If-None-Match requires: the
// body tag matches whatever encoding variant the client cached.
func catalogTagMatches(values []string, tag string) bool {
	for _, value := range values {
		for candidate := range strings.SplitSeq(value, ",") {
			candidate = strings.TrimSpace(candidate)
			if candidate == "*" {
				return true
			}
			candidate = strings.TrimPrefix(candidate, "W/")
			candidate = strings.TrimSuffix(strings.TrimPrefix(candidate, `"`), `"`)
			candidate = strings.TrimSuffix(strings.TrimSuffix(candidate, "-br"), "-gzip")
			if candidate == tag {
				return true
			}
		}
	}
	return false
}
