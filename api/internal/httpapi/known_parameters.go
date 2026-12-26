package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

type openAPIParameter struct {
	Ref  string `yaml:"$ref"`
	Name string `yaml:"name"`
	In   string `yaml:"in"`
}

// documentedQueryParameters reads the query parameters of each documented GET
// route from the embedded spec, keyed by route pattern.
func documentedQueryParameters() (map[string][]string, error) {
	var document struct {
		Paths map[string]struct {
			Get struct {
				Parameters []openAPIParameter `yaml:"parameters"`
			} `yaml:"get"`
		} `yaml:"paths"`
		Components struct {
			Parameters map[string]openAPIParameter `yaml:"parameters"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(publicOpenAPISpec, &document); err != nil {
		return nil, fmt.Errorf("parse public OpenAPI parameters: %w", err)
	}
	result := make(map[string][]string, len(document.Paths))
	for path, item := range document.Paths {
		names := []string{}
		for _, parameter := range item.Get.Parameters {
			if parameter.Ref != "" {
				parameter = document.Components.Parameters[strings.TrimPrefix(parameter.Ref, "#/components/parameters/")]
			}
			if parameter.In == "query" {
				names = append(names, parameter.Name)
			}
		}
		result[path] = names
	}
	return result, nil
}

// documentedParametersOnly rejects a query parameter missing from the public
// spec. Ignoring it would answer another question than the one asked: a search
// sent as "q" would return the whole catalog.
func documentedParametersOnly() (func(http.Handler) http.Handler, error) {
	known, err := documentedQueryParameters()
	if err != nil {
		return nil, err
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			accepted := known[chi.RouteContext(r.Context()).RoutePattern()]
			unknown := ""
			for name := range r.URL.Query() {
				// The smallest name keeps the message stable for a given URL.
				if !slices.Contains(accepted, name) && (unknown == "" || name < unknown) {
					unknown = name
				}
			}
			if unknown != "" {
				writeError(w, http.StatusBadRequest, "invalid_query", unknownParameterMessage(unknown, accepted))
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

func unknownParameterMessage(name string, accepted []string) string {
	if runes := []rune(name); len(runes) > 40 {
		name = string(runes[:40]) + "…"
	}
	if len(accepted) == 0 {
		return fmt.Sprintf("Paramètre inconnu : %s. Cette route n'accepte aucun paramètre.", name)
	}
	return fmt.Sprintf("Paramètre inconnu : %s. Paramètres acceptés : %s.", name, strings.Join(accepted, ", "))
}
