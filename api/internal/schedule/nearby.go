package schedule

import (
	"fmt"
	"math"
	"slices"
)

const (
	DefaultNearRadiusKM = 5.0
	MaxNearRadiusKM     = 100.0

	earthRadiusKM = 6371.0088
)

// NearQuery selects the cinemas around a point. Cinemas without a known
// position never match.
type NearQuery struct {
	Latitude  float64
	Longitude float64
	RadiusKM  float64
}

// theaterDistances maps a theater position to its distance in kilometres. It is
// nil outside a search around a point.
type theaterDistances map[int]float64

// rounded returns the distance to the nearest 10 metres, or nil without one.
func (d theaterDistances) rounded(position int) *float64 {
	distance, ok := d[position]
	if !ok {
		return nil
	}
	distance = math.Round(distance*100) / 100
	return &distance
}

func (q NearQuery) validate() error {
	// Negated comparisons also refuse NaN.
	if !(q.Latitude >= -90 && q.Latitude <= 90) || !(q.Longitude >= -180 && q.Longitude <= 180) {
		return invalid("Le paramètre near doit respecter le format latitude,longitude en degrés décimaux, par exemple 48.857,2.352.")
	}
	if !(q.RadiusKM > 0 && q.RadiusKM <= MaxNearRadiusKM) {
		return invalid(fmt.Sprintf("Le paramètre radius_km doit être un nombre supérieur à 0 et inférieur ou égal à %g.", MaxNearRadiusKM))
	}
	return nil
}

// nearbyTheaters lists the theaters within the radius, nearest first.
func (view *SnapshotView) nearbyTheaters(query NearQuery) ([]int, theaterDistances, error) {
	if err := query.validate(); err != nil {
		return nil, nil, err
	}
	positions, distances := []int{}, theaterDistances{}
	// The catalog order breaks ties, so equal distances stay deterministic.
	for _, position := range view.theaterCatalog {
		theater := view.data.Theaters[position]
		if theater.Latitude == nil || theater.Longitude == nil {
			continue
		}
		distance := haversineKM(query.Latitude, query.Longitude, *theater.Latitude, *theater.Longitude)
		if distance <= query.RadiusKM {
			positions = append(positions, position)
			distances[position] = distance
		}
	}
	slices.SortStableFunc(positions, func(left, right int) int {
		switch {
		case distances[left] < distances[right]:
			return -1
		case distances[left] > distances[right]:
			return 1
		}
		return 0
	})
	return positions, distances, nil
}

// boundedNearbyTheaters applies the limit of theater lists to a search around a
// point: the radius that reaches it depends on the place.
func (view *SnapshotView) boundedNearbyTheaters(query NearQuery) ([]int, theaterDistances, error) {
	positions, distances, err := view.nearbyTheaters(query)
	if err == nil && len(positions) > MaxSelectedTheaters {
		return nil, nil, invalid(fmt.Sprintf("La zone demandée contient %d cinémas, pour %d au plus : réduisez radius_km.", len(positions), MaxSelectedTheaters))
	}
	return positions, distances, err
}

func haversineKM(latitude1, longitude1, latitude2, longitude2 float64) float64 {
	const radians = math.Pi / 180
	sinLatitude := math.Sin((latitude2 - latitude1) * radians / 2)
	sinLongitude := math.Sin((longitude2 - longitude1) * radians / 2)
	a := sinLatitude*sinLatitude + math.Cos(latitude1*radians)*math.Cos(latitude2*radians)*sinLongitude*sinLongitude
	return 2 * earthRadiusKM * math.Asin(math.Sqrt(min(a, 1)))
}
