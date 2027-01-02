package dataquality

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestEvaluationIsDueAfterAWave(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	ago := func(minutes int) *time.Time {
		at := now.Add(-time.Duration(minutes) * time.Minute)
		return &at
	}
	for name, test := range map[string]struct {
		progress progress
		want     bool
	}{
		"no programme":             {progress{}, false},
		"never evaluated":          {progress{version: 1, publishedAt: ago(1)}, true},
		"wave in progress":         {progress{version: 8, evaluatedVersion: 3, publishedAt: ago(12), evaluatedAt: ago(100)}, false},
		"end of the wave":          {progress{version: 8, evaluatedVersion: 3, publishedAt: ago(20), evaluatedAt: ago(100)}, true},
		"uninterrupted":            {progress{version: 8, evaluatedVersion: 3, publishedAt: ago(1), evaluatedAt: ago(180)}, true},
		"same programme":           {progress{version: 8, evaluatedVersion: 8, publishedAt: ago(200), evaluatedAt: ago(180)}, false},
		"same programme, long ago": {progress{version: 8, evaluatedVersion: 8, publishedAt: ago(400), evaluatedAt: ago(360)}, true},
	} {
		if got := due(test.progress, now); got != test.want {
			t.Errorf("%s: due=%v", name, got)
		}
	}
}

func TestRetrySpacesAttempts(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	var attempts retry
	if !attempts.ready(now) {
		t.Fatal("first attempt delayed")
	}
	for _, want := range []time.Duration{2, 4, 8, 16, 32, 60, 60} {
		attempts.record(false, now)
		if attempts.next != now.Add(want*time.Minute) || attempts.ready(now) {
			t.Fatalf("next=%v want %dm", attempts.next.Sub(now), want)
		}
	}
	attempts.record(true, now)
	if !attempts.ready(now) {
		t.Fatal("success must reset the delay")
	}
}

func TestNotificationGroupsAlerts(t *testing.T) {
	got := notificationMessage([]Alert{
		{Check: "emptying", Name: "Le Rex", City: "Châtenay-Malabry", Message: "3 séances sur 7 jours, contre 69 par semaine d’habitude"},
		{Check: "emptying", Name: "Ciné Lille", City: "Lille", Message: "Aucune séance sur 7 jours, contre 5 par semaine d’habitude"},
		{Check: "night_showtimes", Name: "Le Champo", City: "Paris", Message: "@everyone **Nuit** le 10 janvier à 03:00"},
	}, "https://messeances.fr/admin/data-quality")
	want := `**Qualité des données** : 3 nouvelles alertes

**Cinéma qui se vide**
- Le Rex (Châtenay-Malabry) : 3 séances sur 7 jours, contre 69 par semaine d’habitude
- Ciné Lille : Aucune séance sur 7 jours, contre 5 par semaine d’habitude

**Séance entre 1 h 30 et 8 h**
- Le Champo (Paris) : @` + "\u200b" + `everyone \*\*Nuit\*\* le 10 janvier à 03:00

<https://messeances.fr/admin/data-quality>`
	if got != want {
		t.Fatalf("message=%q", got)
	}
}

func TestNotificationStaysUnderTheLimit(t *testing.T) {
	alerts := make([]Alert, 700)
	for i := range alerts {
		alerts[i] = Alert{Check: "emptying", Name: fmt.Sprintf("Cinéma %d", i), City: "Ville", Message: "Aucune séance sur 7 jours, contre 69 par semaine d’habitude"}
	}
	got := notificationMessage(alerts, "https://messeances.fr/admin/data-quality")
	listed := strings.Count(got, "\n- ")
	if length := utf8.RuneCountInString(got); length > 1800 || listed < 10 || !strings.Contains(got, fmt.Sprintf("Et %d autres.", 700-listed)) || !strings.Contains(got, "700 nouvelles alertes") {
		t.Fatalf("length=%d listed=%d message=%q", length, listed, got)
	}
}
