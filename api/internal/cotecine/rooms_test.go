package cotecine

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"messeances/api/internal/schedule"
)

type roomFormat struct {
	room   string
	format schedule.Format
}

// byStart returns the room and format of a theater's sessions by start.
func byStart(data schedule.Dataset, theater string) map[string]roomFormat {
	result := map[string]roomFormat{}
	for _, s := range data.Showtimes {
		if s.TheaterID == theater {
			result[s.StartTime.In(paris).Format("02 15h04")] = roomFormat{s.Room, s.Format}
		}
	}
	return result
}

func TestSyncReadsRoomsAndFormatsFromPictograms(t *testing.T) {
	g := fixtures()
	g.pages[siteA] = []string{page("1824", siteA, national(
		fixtureSession{day: 2, clock: "10h00", tag: "tag_vf_new", link: true, hall: "7", images: []string{"tag_3D", "sal_02"}},
		fixtureSession{day: 2, clock: "11h00", tag: "tag_vf_new", link: true, hall: "7", images: []string{"mer_3D"}},
		fixtureSession{day: 2, clock: "12h00", tag: "tag_vf_new", link: true, hall: "8", images: []string{"tag_infinity_vision", "tag_3D", "sal_10"}},
		fixtureSession{day: 2, clock: "13h00", tag: "tag_vf_new", link: true, hall: "9", images: []string{"tag_laser", "tag_4k_new"}},
		fixtureSession{day: 2, clock: "14h00", tag: "tag_vf_new", link: true, hall: "10", images: []string{"sal_01", "sal_03"}},
		fixtureSession{day: 1, clock: "10h00", tag: "tag_vf_new", images: []string{"tag_NONPMR", "tag_grex_slarge_2023"}},
		// An auditorium id shown under two names names no other session.
		fixtureSession{day: 3, clock: "10h00", tag: "tag_vf_new", link: true, hall: "11", images: []string{"sal_04"}},
		fixtureSession{day: 3, clock: "11h00", tag: "tag_vf_new", link: true, hall: "11", images: []string{"sal_05"}},
		fixtureSession{day: 3, clock: "12h00", tag: "tag_vf_new", link: true, hall: "11", images: []string{"sal_04"}},
		fixtureSession{day: 3, clock: "13h00", tag: "tag_vf_new", link: true, hall: "11"},
	))}
	data, _, err := run(g, sources()...)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]roomFormat{
		"26 10h00": {"Salle 2", schedule.Format3D},
		"26 11h00": {"Salle 2", schedule.Format3D},
		"26 12h00": {"Salle 10", schedule.FormatInfinityVision},
		"26 13h00": {"", schedule.Format2D},
		"26 14h00": {"", schedule.Format2D},
		"25 10h00": {"Salle Grand Large", schedule.Format2D},
		"27 10h00": {"Salle 4", schedule.Format2D},
		"27 11h00": {"Salle 5", schedule.Format2D},
		"27 12h00": {"Salle 4", schedule.Format2D},
		"27 13h00": {"", schedule.Format2D},
	}
	if got := byStart(data, "cotecine-1824"); !maps.Equal(got, want) {
		t.Fatalf("got=%v\nwant=%v", got, want)
	}
	if _, err := schedule.PreparePublication(data); err != nil {
		t.Fatal(err)
	}
}

// rexFixtures is a funnel whose cinema also has a programme page, which lists
// one of its films on one of its days.
func rexFixtures() (*fixtureGetter, Source) {
	g := funnelFixtures()
	g.pages[funnel] = []string{page("577", funnel, fixtureFilm{id: "614278", title: "L'Être Aimé", sessions: []fixtureSession{
		{day: 1, clock: "20h00", tag: "tag_vost_new", link: true, hall: "9980", images: []string{"tag_infinity_vision", "tag_grex_slarge_2023"}},
		{day: 1, clock: "18h00", tag: "tag_vf_new", link: true, hall: "12", images: []string{"tag_dolby_new", "tag_grex_s3"}},
	}})}
	source := ticketingSource()
	source.ProgrammePage = true
	return g, source
}

func TestSyncCompletesFunnelWithProgrammePage(t *testing.T) {
	g, source := rexFixtures()
	data, summary, err := run(g, source)
	if err != nil || summary.Showtimes != 4 || summary.Skipped != 2 || summary.ProgrammePageFailures != 0 || g.calls[funnel] != 1 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	want := map[string]roomFormat{
		"25 20h00": {"Salle Grand Large", schedule.FormatInfinityVision},
		// Not on the page: the auditorium id gives the room, and the format of
		// the label is kept.
		"25 09h45": {"Salle Rex 3", schedule.Format3D},
		"27 00h15": {"Salle Rex 3", schedule.Format2D},
		"25 21h00": {"", schedule.Format2D},
	}
	if got := byStart(data, "cotecine-577"); !maps.Equal(got, want) {
		t.Fatalf("got=%v\nwant=%v", got, want)
	}
}

func TestSyncPublishesFunnelWithoutItsProgrammePage(t *testing.T) {
	for name, change := range map[string]func(*fixtureGetter){
		"transport":       func(g *fixtureGetter) { g.failOn = funnel },
		"foreign theater": func(g *fixtureGetter) { g.pages[funnel] = []string{page("578", funnel)} },
	} {
		g, source := rexFixtures()
		change(g)
		data, summary, err := run(g, source)
		if err != nil || summary.Showtimes != 4 || summary.ProgrammePageFailures != 1 {
			t.Fatalf("%s: summary=%+v err=%v", name, summary, err)
		}
		if got := byStart(data, "cotecine-577")["25 20h00"]; got != (roomFormat{"", schedule.Format2D}) {
			t.Fatalf("%s: evening=%v", name, got)
		}
	}
	// A cinema without the option is never asked for the page.
	g, source := rexFixtures()
	source.ProgrammePage = false
	if _, _, err := run(g, source); err != nil || g.calls[funnel] != 0 {
		t.Fatalf("page requested %d times err=%v", g.calls[funnel], err)
	}
}

func TestTicketingReadsSubtitledFrenchVersion(t *testing.T) {
	start := time.Date(2026, 11, 25, 20, 0, 0, 0, paris)
	slots, skipped, err := readSlots(map[string]string{fmt.Sprintf("%d/VFST/5", start.Unix()): "20h00 - VFST"}, funnel, "1", "2026-11-25", paris)
	if err != nil || skipped != 0 || len(slots) != 1 || slots[0].language != schedule.LanguageVFSTF || slots[0].version != "VFSTF" || slots[0].hall != "5" {
		t.Fatalf("slots=%+v skipped=%d err=%v", slots, skipped, err)
	}
}
