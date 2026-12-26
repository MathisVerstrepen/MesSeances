package observability

import "strings"

// knownConsumers maps the User-Agent prefix that a third-party site declares
// when it calls the public API to its consumer label. Only listed consumers
// are counted, because a raw User-Agent label would let any client create
// unbounded metric series. A User-Agent is self-declared, so these counts
// measure volume and must never grant anything.
var knownConsumers = []struct{ prefix, name string }{
	// examedia.fr sends "EXAMEDIA (+https://examedia.fr)".
	{prefix: "examedia", name: "examedia"},
	// vixeo.app sends "Vixeo (+https://vixeo.app)".
	{prefix: "vixeo", name: "vixeo"},
	// Sends "Raccord/1.0 (local cinema schedule reader)".
	{prefix: "raccord", name: "raccord"},
	// Sends "RadarCine/3.0 (outil personnel, ...)".
	{prefix: "radarcine", name: "radarcine"},
	// Sends "CineNight/0.6 (cinema showtimes)".
	{prefix: "cinenight", name: "cinenight"},
	// rues-de-paris.fr sends "rues-de-paris.fr/1.0 (+https://rues-de-paris.fr ; ...)".
	{prefix: "rues-de-paris.fr", name: "rues-de-paris"},
}

// knownConsumer returns the consumer label of a User-Agent, or an empty string.
// The prefix matches case-insensitively and must end the User-Agent or be
// followed by a character other than a letter or digit.
func knownConsumer(userAgent string) string {
	for _, consumer := range knownConsumers {
		if len(userAgent) < len(consumer.prefix) || !strings.EqualFold(userAgent[:len(consumer.prefix)], consumer.prefix) {
			continue
		}
		rest := userAgent[len(consumer.prefix):]
		if rest == "" || !isASCIIAlphanumeric(rest[0]) {
			return consumer.name
		}
	}
	return ""
}

func isASCIIAlphanumeric(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
