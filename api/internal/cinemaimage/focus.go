package cinemaimage

// Focus is the framing point of a photo, in percent of its width and height: the
// point that stays at the same relative place of any cropped box, as CSS
// object-position does. The zero value means that no point was chosen.
type Focus struct {
	X   int `json:"x"`
	Y   int `json:"y"`
	set bool
}

// NewFocus returns ErrRequest for a point outside the photo.
func NewFocus(x, y int) (Focus, error) {
	if x < 0 || x > 100 || y < 0 || y > 100 {
		return Focus{}, ErrRequest
	}
	return Focus{X: x, Y: y, set: true}, nil
}

// IsZero tells a missing point from the top left corner; encoding/json uses it.
func (f Focus) IsZero() bool { return !f.set }

// columns returns the stored form: two values or two NULL.
func (f Focus) columns() (x, y *int) {
	if !f.set {
		return nil, nil
	}
	return &f.X, &f.Y
}

func focusFromColumns(x, y *int) (Focus, error) {
	if x == nil || y == nil {
		return Focus{}, nil
	}
	return NewFocus(*x, *y)
}
