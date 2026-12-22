package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/cinemaimage"
)

func noStorePublicTheaterImages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// A revision number is never reused, so its bytes never change.
const publicTheaterImageCacheControl = "public, max-age=2592000, immutable"

// publicTheaterImage serves the stored photo, or a reduced copy of it when the
// route has a width.
func (api *API) publicTheaterImage(w http.ResponseWriter, r *http.Request) {
	id, ok := cinemaPath(r)
	revision, valid := cinemaRevision(chi.URLParam(r, "revision"))
	if !ok || !valid || revision == 0 || api.publicTheaterImages == nil {
		writePublicTheaterImageError(w, cinemaimage.ErrImageNotFound)
		return
	}
	width, reduced, valid := theaterImageWidth(r)
	if !valid {
		writePublicTheaterImageError(w, cinemaimage.ErrImageNotFound)
		return
	}
	timeout := 2 * time.Second
	if reduced {
		timeout = 10 * time.Second // the first read creates the copy
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	var b []byte
	var err error
	exact := true
	if reduced {
		b, exact, err = api.publicTheaterImages.ReadVariant(ctx, id, revision, width)
	} else {
		b, err = api.publicTheaterImages.Read(ctx, id, revision)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		writePublicTheaterImageError(w, err)
		return
	}
	if exact {
		w.Header().Set("Cache-Control", publicTheaterImageCacheControl)
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Content-Disposition", `inline; filename="cinema.webp"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func theaterImageWidth(r *http.Request) (width int, reduced, valid bool) {
	raw := chi.URLParam(r, "width")
	if raw == "" {
		return 0, false, true
	}
	width, err := strconv.Atoi(raw)
	return width, true, err == nil && strconv.Itoa(width) == raw && cinemaimage.ValidVariantWidth(width)
}

func writePublicTheaterImageError(w http.ResponseWriter, err error) {
	if errors.Is(err, cinemaimage.ErrNotFound) || errors.Is(err, cinemaimage.ErrImageNotFound) || errors.Is(err, cinemaimage.ErrRequest) {
		writeError(w, http.StatusNotFound, "cinema_image_not_found", "Image introuvable.")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "cinema_images_unavailable", "Images des cinémas indisponibles.")
}
