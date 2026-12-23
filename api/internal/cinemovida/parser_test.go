package cinemovida

import (
	"fmt"
	"testing"
)

func TestMovieRuntimeSeconds(t *testing.T) {
	for _, tc := range []struct {
		name    string
		field   string
		minutes int
		invalid bool
	}{
		{name: "missing"},
		{name: "null", field: `,"runtime":null`},
		{name: "zero", field: `,"runtime":0`},
		{name: "one minute", field: `,"runtime":60`, minutes: 1},
		{name: "seconds", field: `,"runtime":6059`, minutes: 100},
		{name: "negative", field: `,"runtime":-1`, invalid: true},
		{name: "subminute", field: `,"runtime":59`, invalid: true},
		{name: "duration overflow", field: `,"runtime":9223372036854775807`, invalid: true},
		{name: "wrong type", field: `,"runtime":"0"`, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`[{"id":"c2581","title":"Croire aux arbres"%s}]`, tc.field)
			movies, err := parseMovies([]byte(body))
			if tc.invalid {
				if err == nil {
					t.Fatal("invalid runtime accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(movies) != 1 || movies["c2581"].RuntimeMinutes != tc.minutes || movies["c2581"].Title != "Croire aux arbres" {
				t.Fatal("movie or runtime lost")
			}
		})
	}
}

func TestMoviePosterFocusPoint(t *testing.T) {
	const image = "https://all.web.img.acsta.net/pictures/19/06/04/poster.jpg"
	for _, tc := range []struct {
		name, poster, want string
		invalid            bool
	}{
		{name: "plain", poster: image, want: image},
		{name: "focus point", poster: image + "?coixp=51&coiyp=70", want: image},
		{name: "other query", poster: image + "?width=100", invalid: true},
		{name: "extra parameter", poster: image + "?coixp=51&coiyp=70&width=100", invalid: true},
		{name: "partial focus point", poster: image + "?coixp=51", invalid: true},
		{name: "invalid focus point", poster: image + "?coixp=51&coiyp=x", invalid: true},
		{name: "repeated focus point", poster: image + "?coixp=51&coiyp=70?coixp=51&coiyp=70", invalid: true},
		{name: "fragment", poster: image + "?coixp=51&coiyp=70#x", invalid: true},
		{name: "unsafe path", poster: "https://all.web.img.acsta.net/a/../b.jpg?coixp=51&coiyp=70", invalid: true},
		{name: "insecure scheme", poster: "http://all.web.img.acsta.net/b.jpg?coixp=51&coiyp=70", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			movies, err := parseMovies(fmt.Appendf(nil, `[{"id":255519,"title":"Casse-Noisette","poster":%q}]`, tc.poster))
			if tc.invalid {
				if err == nil {
					t.Fatal("unsafe poster accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if movies["255519"].PosterURL != tc.want {
				t.Fatalf("poster = %q", movies["255519"].PosterURL)
			}
		})
	}
}
