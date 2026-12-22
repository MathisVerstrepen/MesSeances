package veo

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"messeances/api/internal/schedule"
)

func TestSyncCasteliaVOST(t *testing.T) {
	for _, flags := range []struct{ name, features string }{
		{"version alone", `"video_3d"`}, {"ST feature", `"video_3d","ST"`}, {"subtitle feature", `"video_3d","subtitle"`},
	} {
		t.Run(flags.name, func(t *testing.T) {
			f := &fixtureGetter{modify: func(op Operation, _ string, b []byte) ([]byte, error) {
				if op == OperationCastelia {
					b = []byte(strings.NewReplacer(`"version":"VO"`, `"version":"VOST","headline":"Ciné-débat"`, `"features":["ST"]`, `"features":[`+flags.features+`]`, `https://images.ticketingcine.fr/assets/global/600/FR/fixture.jpg`, ``).Replace(string(b)))
					b = repeatFirstSession(t, b)
				}
				return b, nil
			}}
			d, _, err := Sync(t.Context(), f, fixtureOptions())
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, r := range d.Showtimes {
				if r.TheaterID != "veo-EMS1361" {
					continue
				}
				found = true
				if r.Language != schedule.LanguageVOSTFR || r.ProviderVersion != "VOST" || r.Format != schedule.Format3D {
					t.Fatalf("unexpected VOST mapping: %+v", r)
				}
				if !slices.Equal(r.Labels, []schedule.SessionLabel{schedule.LabelDebate}) {
					t.Fatalf("labels=%v", r.Labels)
				}
			}
			if !found {
				t.Fatal("missing VOST showing")
			}
		})
	}
}

// repeatFirstSession lists a session twice, the second time without its note.
func repeatFirstSession(t *testing.T, body []byte) []byte {
	t.Helper()
	var program map[string]any
	if err := json.Unmarshal(body, &program); err != nil {
		t.Fatal(err)
	}
	repeated := false
	var visit func(value any)
	visit = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if sessions, ok := v["sessions"].([]any); ok && len(sessions) > 0 && !repeated {
				again := maps.Clone(sessions[0].(map[string]any))
				delete(again, "headline")
				v["sessions"], repeated = append(sessions, again), true
				return
			}
			for _, child := range v {
				visit(child)
			}
		case []any:
			for _, child := range v {
				visit(child)
			}
		}
	}
	visit(program)
	encoded, err := json.Marshal(program)
	if err != nil || !repeated {
		t.Fatalf("no session to repeat: %v", err)
	}
	return encoded
}
