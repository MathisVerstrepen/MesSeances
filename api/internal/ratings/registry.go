package ratings

import (
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/syncproxy"
)

// Dependencies is what sources may need.
type Dependencies struct {
	Pool    *pgxpool.Pool
	Proxies []syncproxy.Proxy
	Timeout time.Duration // Of one page request.
}

// registry lists every site that can be read, by the name used in RATING_SOURCES.
var registry = map[string]func(Dependencies) (Source, error){
	"allocine":     allocine,
	"imdb":         imdb,
	"letterboxd":   letterboxd,
	"senscritique": sensCritique,
	"ugc":          ugc,
}

// Sources builds the sites named in a comma-separated list. An empty list turns
// rating extraction off.
func Sources(names string, deps Dependencies) ([]Source, error) {
	if strings.TrimSpace(names) == "" {
		return nil, nil
	}
	sources, seen := []Source{}, map[string]bool{}
	for _, name := range strings.Split(names, ",") {
		name = strings.TrimSpace(name)
		build, known := registry[name]
		if !known || seen[name] {
			return nil, errors.New("unknown or repeated rating source")
		}
		seen[name] = true
		source, err := build(deps)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, nil
}
