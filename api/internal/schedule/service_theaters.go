package schedule

import "strings"

// CatalogView returns the current immutable snapshot. A new view is published
// only when the snapshot revision changes, so callers may key derived caches on
// its identity and pass it to TheatersIn for a coherent read.
func (s *Service) CatalogView() *SnapshotView { return s.source.Snapshot() }

func (s *Service) Theaters(query TheaterCatalogQuery) []TheaterCatalogItem {
	return s.TheatersIn(s.source.Snapshot(), query)
}

// TheatersNear lists the cinemas around a point, nearest first.
func (s *Service) TheatersNear(near NearQuery, chain Provider) ([]TheaterCatalogItem, error) {
	view := s.source.Snapshot()
	positions, distances, err := view.nearbyTheaters(near)
	if err != nil {
		return nil, err
	}
	return theaterCatalogItems(view, positions, distances, chain), nil
}

// TheatersIn lists the catalog of one snapshot returned by CatalogView.
func (s *Service) TheatersIn(view *SnapshotView, query TheaterCatalogQuery) []TheaterCatalogItem {
	city := strings.TrimSpace(query.City)
	positions := view.theaterCatalog
	if city != "" {
		positions = view.catalogPositionsForCities(s.cityLookupValues(city))
	}
	return theaterCatalogItems(view, positions, nil, query.Chain)
}

func theaterCatalogItems(view *SnapshotView, positions []int, distances theaterDistances, chainFilter Provider) []TheaterCatalogItem {
	chain := strings.TrimSpace(string(chainFilter))
	if !validChain(strings.ToLower(chain)) && chain != "" {
		return []TheaterCatalogItem{}
	}
	result := make([]TheaterCatalogItem, 0, len(positions))
	for _, position := range positions {
		theater := view.data.Theaters[position]
		provider := recordProvider(theater.Provider, theater.ID)
		if !chainMatches(chain, provider, theater.ID) {
			continue
		}
		base := materializeTheater(view, position)
		result = append(result, TheaterCatalogItem{Technologies: append([]Format{}, view.theaterTechnologies[position]...), Provider: base.Provider, ID: base.ID, Slug: base.Slug, Name: base.Name, Address: base.Address, City: base.City, CitySlug: base.CitySlug, PostalCode: base.PostalCode, AvailableDates: base.AvailableDates, AvailableFormats: theaterAvailableFormats(view, position), AcceptedPasses: base.AcceptedPasses, Latitude: cloneFloat(theater.Latitude), Longitude: cloneFloat(theater.Longitude), Premium: view.theaterPremium[position].clone(), DistanceKM: distances.rounded(position)})
	}
	return result
}

// Formats are built once per immutable snapshot; requests only copy the small list.
func theaterAvailableFormats(view *SnapshotView, position int) []Format {
	return append([]Format{}, view.theaterFormats[position]...)
}

func materializeTheater(view *SnapshotView, position int) Theater {
	theater := view.data.Theaters[position]
	return Theater{Provider: recordProvider(theater.Provider, theater.ID), ID: theater.ID, Slug: theater.Slug, Name: theater.Name, Address: theater.Address, City: theater.City, CitySlug: view.cityBuckets[view.theaterCity[position]].slug, PostalCode: theater.PostalCode, AvailableDates: append([]string{}, theater.AvailableDates...), AcceptedPasses: append([]string{}, theater.AcceptedPasses...)}
}
