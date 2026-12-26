package cinemaimage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
	webpdecoder "golang.org/x/image/webp"
	"golang.org/x/sys/unix"
)

// variantWidths lists the reduced copies served next to the stored photo. Keep
// in sync with cinemaImageWidths in web/app/utils/cinemaImage.ts.
var variantWidths = [...]int{800, 1600}

// variantWait bounds how long a reader queues behind other reductions before it
// gets the full photo instead.
const variantWait = 3 * time.Second

// ValidVariantWidth reports whether width names a reduced copy.
func ValidVariantWidth(width int) bool {
	for _, w := range variantWidths {
		if w == width {
			return true
		}
	}
	return false
}

func variantName(key string, width int) string {
	return strings.TrimSuffix(key, ".webp") + "-" + strconv.Itoa(width) + ".webp"
}

// baseName returns the stored photo owning a file: itself, or a variant's source.
func baseName(name string) string {
	if variantFile.MatchString(name) {
		return name[:32] + ".webp"
	}
	return name
}

func variantHeight(r Record, width int) int { return max(1, r.Height*width/r.Width) }

// ReadVariant returns the current photo reduced to width, creating and keeping
// the copy on first use. exact is false when the full photo stands in for a copy
// that could not be made: callers must not cache that response.
func (s *Service) ReadVariant(ctx context.Context, id Identity, revision int64, width int) (b []byte, exact bool, err error) {
	if !s.available() {
		return nil, false, ErrStorage
	}
	if !validIdentity(id) || revision < 1 || revision > MaxRevision || !ValidVariantWidth(width) {
		return nil, false, ErrImageNotFound
	}
	r, err := s.repo.Current(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if r.Key == "" || r.Revision != revision || width >= r.Width {
		return nil, false, ErrImageNotFound
	}
	b, err = s.media.variant(ctx, r, width)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if !errors.Is(err, ErrBusy) && !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("cinema_image_variant_failed")
		}
		b, err = s.Read(ctx, id, revision)
		return b, false, err
	}
	current, err := s.repo.Current(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if !current.samePhoto(r) {
		return nil, false, ErrImageNotFound
	}
	return b, true, nil
}

// variant reads a reduced copy or creates it. One reduction runs at a time, apart
// from upload admission so that readers never make an upload fail as busy.
func (s *Store) variant(ctx context.Context, r Record, width int) ([]byte, error) {
	name, height := variantName(r.Key, width), variantHeight(r, width)
	b, err := s.readVariant(name, width, height)
	if !errors.Is(err, os.ErrNotExist) {
		return b, err
	}
	wait := time.NewTimer(variantWait)
	defer wait.Stop()
	select {
	case s.reductions <- struct{}{}:
		defer func() { <-s.reductions }()
	case <-wait.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Another reader may have created it meanwhile.
	b, err = s.readVariant(name, width, height)
	if !errors.Is(err, os.ErrNotExist) {
		return b, err
	}
	source, err := s.Read(ctx, r.Key, r.Width, r.Height, r.Size)
	if err != nil {
		return nil, err
	}
	im, err := webpdecoder.Decode(bytes.NewReader(source))
	if err != nil {
		return nil, ErrStorage
	}
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(out, out.Bounds(), im, im.Bounds(), draw.Src, nil)
	b, err = encodePhoto(ctx, out)
	if err != nil {
		return nil, err
	}
	stage, err := s.stage(ctx, b, name)
	if err != nil {
		return nil, err
	}
	defer stage.Done()
	unlock, err := s.Guard(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	// The photo may have been replaced during the reduction: do not leave a copy behind.
	if _, err = s.root.Lstat(r.Key); err != nil {
		_ = s.remove(stage.temp)
		return nil, os.ErrNotExist
	}
	if _, err = stage.Publish(ctx); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Store) readVariant(name string, width, height int) ([]byte, error) {
	if !variantFile.MatchString(name) {
		return nil, ErrStorage
	}
	f, err := s.root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, ErrStorage
	}
	defer func() { _ = f.Close() }() // read-only descriptor
	i, err := f.Stat()
	if err != nil || !privateFile(i) || i.Size() < 1 || i.Size() > MaxOutput {
		return nil, ErrStorage
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxOutput+1))
	if err != nil || int64(len(b)) != i.Size() {
		return nil, ErrStorage
	}
	cfg, err := webpdecoder.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != width || cfg.Height != height {
		return nil, ErrStorage
	}
	return b, nil
}
