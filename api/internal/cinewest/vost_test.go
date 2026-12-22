package cinewest

import (
	"slices"
	"testing"

	"messeances/api/internal/schedule"
)

func TestSyncTicketVOST(t *testing.T) {
	for _, flags := range []struct {
		name, formats string
		features      []string
	}{
		{name: "version alone"}, {name: "ST format", formats: "ST"}, {name: "subtitle feature", features: []string{"subtitle"}},
	} {
		t.Run(flags.name, func(t *testing.T) {
			f := newFixture()
			p := fixtureTicketProgram(t, f, "EMS1378")
			s := &p.Events[0].Sessions[0]
			s.Version, s.Formats, s.Features = "VOST", flags.formats, append(flags.features, "video_imax", "video_3d")
			s.Comment = "En présence du réalisateur"
			// The same session repeated with another note must not fail the sync.
			again := *s
			again.Comment = ""
			p.Events[0].Sessions = append(p.Events[0].Sessions, again)
			setFixtureTicketProgram(f, "EMS1378", p)
			d, err := syncFixture(t, f)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, r := range d.Showtimes {
				if r.TheaterID != "cinewest-ticketingcine-EMS1378" {
					continue
				}
				found = true
				if r.Language != schedule.LanguageVOSTFR || r.ProviderVersion != "VOST" || r.Format != schedule.FormatIMAX {
					t.Fatalf("unexpected VOST mapping: %+v", r)
				}
				if !slices.Equal(r.Labels, []schedule.SessionLabel{schedule.LabelFilmTeam}) {
					t.Fatalf("labels=%v", r.Labels)
				}
			}
			if !found {
				t.Fatal("missing VOST showing")
			}
		})
	}
}
