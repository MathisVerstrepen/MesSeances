package boxoffice

import (
	"regexp"

	"messeances/api/internal/schedule"
)

// exhibitorTag is a label a cinema defines itself, BoostPos.XpEtLabels.CineRencontre
// or BoostPos.Autres.Debat; its group varies from one site to the next.
var exhibitorTag = regexp.MustCompile(`^BoostPos\.[A-Za-z]+\.([A-Za-z0-9]+)$`)

var wordBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// SessionLabels reads the session labels and the programmes among the tags of
// one session.
func SessionLabels(tags []string) []schedule.SessionLabel {
	var labels []schedule.SessionLabel
	for _, tag := range tags {
		if match := exhibitorTag.FindStringSubmatch(tag); match != nil {
			name := wordBoundary.ReplaceAllString(match[1], "$1 $2")
			labels = append(labels, schedule.SessionLabelsFromText(name, "")...)
			labels = append(labels, schedule.SelectionsFromText(name)...)
		}
	}
	return schedule.NewSessionLabels(labels...)
}
