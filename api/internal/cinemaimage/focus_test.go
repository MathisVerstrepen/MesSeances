package cinemaimage

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFocusBoundsAndJSON(t *testing.T) {
	for _, point := range [][2]int{{-1, 0}, {0, -1}, {101, 0}, {0, 101}} {
		if focus, err := NewFocus(point[0], point[1]); !errors.Is(err, ErrRequest) || !focus.IsZero() {
			t.Fatal(point, focus, err)
		}
	}
	corner, err := NewFocus(0, 0)
	if err != nil || corner.IsZero() {
		t.Fatal("the top left corner is a chosen point", err)
	}
	for _, tc := range []struct {
		focus Focus
		want  string
	}{
		{Focus{}, `{"url":"/x","width":2,"height":1}`},
		{corner, `{"url":"/x","width":2,"height":1,"focus":{"x":0,"y":0}}`},
	} {
		body, err := json.Marshal(PublicImage{URL: "/x", Width: 2, Height: 1, Focus: tc.focus})
		if err != nil || string(body) != tc.want {
			t.Fatal(string(body), err)
		}
	}
}

func TestServiceFocus(t *testing.T) {
	s, r, id := serviceFixture(t)
	ctx := t.Context()
	focus, err := NewFocus(33, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetFocus(ctx, id, 0, focus); !errors.Is(err, ErrImageNotFound) {
		t.Fatal("focus without a photo", err)
	}
	if _, err := upload(t, s, id, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetFocus(ctx, id, 0, focus); !errors.Is(err, ErrConflict) {
		t.Fatal("stale revision", err)
	}
	out, err := s.SetFocus(ctx, id, 1, focus)
	if err != nil || out.ImageRevision != 1 || out.Image == nil || out.Image.Focus != focus {
		t.Fatalf("%+v %v", out, err)
	}
	public, err := s.PublicImage(ctx, id)
	if err != nil || public == nil || public.Focus != focus {
		t.Fatalf("%+v %v", public, err)
	}
	// The photo bytes stay readable at the same revision.
	if _, err := s.Read(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	if out, err = s.SetFocus(ctx, id, 1, Focus{}); err != nil || !out.Image.Focus.IsZero() {
		t.Fatalf("%+v %v", out, err)
	}
	// A new photo comes with its own point, or none: never the previous one.
	if _, err = s.SetFocus(ctx, id, 1, focus); err != nil {
		t.Fatal(err)
	}
	if out, err = upload(t, s, id, 1); err != nil || !out.Image.Focus.IsZero() {
		t.Fatalf("%+v %v", out, err)
	}
	b := pngPhoto(t, 20, 10)
	out, err = s.Upload(ctx, id, func() (UploadInput, error) {
		return UploadInput{ExpectedRevision: 2, Bytes: b, ContentType: "image/png", Focus: focus}, nil
	})
	if err != nil || out.Image.Focus != focus || r.records[id].Focus != focus {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err = s.Remove(ctx, id, 3); err != nil || out.Image != nil || !r.records[id].Focus.IsZero() {
		t.Fatalf("%+v %v", out, err)
	}
}
