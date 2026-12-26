package geocoding

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Inventory reads every cinema of the current schedule with its stored
// position and its number of sessions still to come.
func (s *PostgresResolutionStore) Inventory(ctx context.Context, now time.Time) ([]TheaterPosition, error) {
	rows, err := s.pool.Query(ctx, `SELECT t.provider,t.provider_id,t.id,t.slug,t.name,t.address,t.postal_code,t.city,COALESCE(upcoming.sessions,0),
       l.status,l.updated_at,l.latitude,l.longitude,l.address_hash,l.matched_label,l.match_score,l.manual_origin,l.verified_at,
       l.candidate_latitude,l.candidate_longitude,l.candidate_postal_code,l.candidate_city,l.candidate_type
FROM schedule_snapshot snapshot
JOIN theaters t ON t.generation_id=snapshot.version
LEFT JOIN theater_locations l ON l.provider=t.provider AND l.provider_theater_id=t.provider_id
LEFT JOIN (
	SELECT s.theater_id,count(*) AS sessions FROM showtimes s
	WHERE s.generation_id=(SELECT version FROM schedule_snapshot WHERE singleton=true) AND s.service_date>=$1::date AND s.start_time>=$2
	GROUP BY s.theater_id
) upcoming ON upcoming.theater_id=t.id
WHERE snapshot.singleton=true
ORDER BY t.provider,t.provider_id,t.id`, upcomingSince(now), now)
	if err != nil {
		return nil, fmt.Errorf("read theater positions failed")
	}
	defer rows.Close()
	items := []TheaterPosition{}
	for rows.Next() {
		var item TheaterPosition
		var status, hash, label, origin, candidatePostalCode, candidateCity, candidateType *string
		var updatedAt, verifiedAt *time.Time
		var latitude, longitude, score, candidateLatitude, candidateLongitude *float64
		if err := rows.Scan(&item.Provider, &item.ProviderTheaterID, &item.TheaterID, &item.Slug, &item.Name, &item.Address, &item.PostalCode, &item.City, &item.UpcomingShowtimes,
			&status, &updatedAt, &latitude, &longitude, &hash, &label, &score, &origin, &verifiedAt,
			&candidateLatitude, &candidateLongitude, &candidatePostalCode, &candidateCity, &candidateType); err != nil {
			return nil, fmt.Errorf("read theater positions failed")
		}
		if status != nil && updatedAt != nil {
			item.Location = &Location{
				Provider: item.Provider, ProviderTheaterID: item.ProviderTheaterID,
				Latitude: latitude, Longitude: longitude, MatchedLabel: strings.TrimSpace(value(label)), MatchScore: score,
				AddressHash: value(hash), Status: Status(*status), UpdatedAt: *updatedAt, Origin: Origin(value(origin)), VerifiedAt: verifiedAt,
			}
			if item.Location.Status == StatusAmbiguous {
				item.Location.Suggestion = &CandidateSuggestion{Latitude: candidateLatitude, Longitude: candidateLongitude, PostalCode: value(candidatePostalCode), City: value(candidateCity), Type: value(candidateType)}
			}
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read theater positions failed")
	}
	return items, nil
}
