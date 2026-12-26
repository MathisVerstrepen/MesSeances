package cinemaimage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	webpdecoder "golang.org/x/image/webp"
)

func uploadSized(t *testing.T, s *Service, id Identity, expected int64, w, h int) {
	t.Helper()
	b := pngPhoto(t, w, h)
	if _, e := s.Upload(t.Context(), id, func() (UploadInput, error) {
		return UploadInput{ExpectedRevision: expected, Bytes: b, ContentType: "image/png"}, nil
	}); e != nil {
		t.Fatal(e)
	}
}

func exists(s *Service, name string) bool {
	_, e := s.media.root.Stat(name)
	return e == nil
}

// Encoding is many times slower with the race detector. The fake clock stands still
// while it runs, so it never uses up the upload limit on a slow machine.
func TestServiceReadVariantCreatesAndKeepsCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r, id := serviceFixture(t)
		uploadSized(t, s, id, 0, 2000, 1000)
		key := r.records[id].Key
		for width, height := range map[int]int{800: 400, 1600: 800} {
			if exists(s, variantName(key, width)) {
				t.Fatal("copy created before first use")
			}
			first, exact, e := s.ReadVariant(t.Context(), id, 1, width)
			if e != nil || !exact {
				t.Fatal(exact, e)
			}
			cfg, e := webpdecoder.DecodeConfig(bytes.NewReader(first))
			if e != nil || cfg.Width != width || cfg.Height != height {
				t.Fatal(cfg, e)
			}
			info, e := s.media.root.Stat(variantName(key, width))
			if e != nil {
				t.Fatal(e)
			}
			again, exact, e := s.ReadVariant(t.Context(), id, 1, width)
			if e != nil || !exact || !bytes.Equal(first, again) {
				t.Fatal("stored copy not reused", e)
			}
			if after, e := s.media.root.Stat(variantName(key, width)); e != nil || !os.SameFile(info, after) {
				t.Fatal("copy rebuilt", e)
			}
		}
		entries, e := os.ReadDir(s.media.root.Name())
		if e != nil || len(entries) != 4 { // lock, photo and two copies
			t.Fatal(entries, e)
		}
		uploadSized(t, s, id, 1, 2000, 1000)
		if exists(s, key) || exists(s, variantName(key, 800)) || exists(s, variantName(key, 1600)) {
			t.Fatal("replaced photo left files")
		}
		if _, _, e = s.ReadVariant(t.Context(), id, 1, 800); !errors.Is(e, ErrImageNotFound) {
			t.Fatal("obsolete revision served", e)
		}
		key = r.records[id].Key
		if _, _, e = s.ReadVariant(t.Context(), id, 2, 800); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Remove(t.Context(), id, 2); e != nil {
			t.Fatal(e)
		}
		if exists(s, key) || exists(s, variantName(key, 800)) {
			t.Fatal("removed photo left files")
		}
	})
}

func TestServiceReadVariantRejectsUnavailableWidths(t *testing.T) {
	s, _, id := serviceFixture(t)
	if _, _, e := s.ReadVariant(t.Context(), id, 1, 800); !errors.Is(e, ErrImageNotFound) {
		t.Fatal(e)
	}
	uploadSized(t, s, id, 0, 800, 400)
	for _, width := range []int{-1, 0, 1, 799, 800, 801, 1600, 2720} {
		if _, _, e := s.ReadVariant(t.Context(), id, 1, width); !errors.Is(e, ErrImageNotFound) {
			t.Fatal(width, e)
		}
	}
	if _, _, e := (*Service)(nil).ReadVariant(t.Context(), id, 1, 800); !errors.Is(e, ErrStorage) {
		t.Fatal(e)
	}
}

// On the fake clock, readers queued behind the first reduction reach variantWait
// only if nothing is running, whatever the speed of the machine.
func TestServiceReadVariantConcurrentFirstUse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, id := serviceFixture(t)
		uploadSized(t, s, id, 0, 1000, 500)
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				if _, exact, e := s.ReadVariant(t.Context(), id, 1, 800); e != nil || !exact {
					t.Error(exact, e)
				}
			})
		}
		wg.Wait()
	})
}

func TestServiceReadVariantFallsBackToFullPhoto(t *testing.T) {
	s, r, id := serviceFixture(t)
	uploadSized(t, s, id, 0, 1000, 500)
	full, e := s.Read(t.Context(), id, 1)
	if e != nil {
		t.Fatal(e)
	}
	// An unreadable copy must not hide the photo, nor pass for the reduced one.
	copyName := variantName(r.records[id].Key, 800)
	if e = os.WriteFile(filepath.Join(s.media.root.Name(), copyName), []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	b, exact, e := s.ReadVariant(t.Context(), id, 1, 800)
	if e != nil || exact || !bytes.Equal(b, full) {
		t.Fatal(exact, e)
	}
	if e = s.media.remove(copyName); e != nil {
		t.Fatal(e)
	}
	// Uploads in progress must not block reductions.
	release, e := s.media.Admit(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if _, exact, e = s.ReadVariant(t.Context(), id, 1, 800); e != nil || !exact {
		t.Fatal(exact, e)
	}
}

func TestServiceReadVariantStopsWaitingWithRequest(t *testing.T) {
	s, _, id := serviceFixture(t)
	uploadSized(t, s, id, 0, 1000, 500)
	s.media.reductions <- struct{}{}
	defer func() { <-s.media.reductions }()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, _, e := s.ReadVariant(ctx, id, 1, 800); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}

func TestStoreSweepKeepsCopiesOfReferencedPhotos(t *testing.T) {
	s := testStore(t)
	kept, orphan := strings.Repeat("a", 32)+".webp", strings.Repeat("b", 32)+".webp"
	old := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{kept, variantName(kept, 800), orphan, variantName(orphan, 1600)} {
		path := filepath.Join(s.root.Name(), name)
		if os.WriteFile(path, []byte{1}, 0600) != nil || os.Chtimes(path, old, old) != nil {
			t.Fatal("fixture write")
		}
	}
	result, e := s.Sweep(t.Context(), time.Now(), func(_ context.Context, names []string) (map[string]bool, error) {
		for _, name := range names {
			if !finalName.MatchString(name) {
				t.Fatal("copy looked up instead of its photo", name)
			}
		}
		return map[string]bool{kept: true}, nil
	})
	if e != nil || result.Deleted != 2 {
		t.Fatal(result, e)
	}
	for name, want := range map[string]bool{kept: true, variantName(kept, 800): true, orphan: false, variantName(orphan, 1600): false} {
		if _, e = s.root.Stat(name); (e == nil) != want {
			t.Fatal(name, e)
		}
	}
}
