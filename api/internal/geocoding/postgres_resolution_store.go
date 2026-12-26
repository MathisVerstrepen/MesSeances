package geocoding

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresResolutionStore struct{ pool *pgxpool.Pool }

func NewPostgresResolutionStore(pool *pgxpool.Pool) *PostgresResolutionStore {
	return &PostgresResolutionStore{pool: pool}
}

func (s *PostgresResolutionStore) Pending(ctx context.Context, limit, offset int) ([]PendingLocation, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, ErrResolutionInvalid
	}
	rows, err := s.pool.Query(ctx, `SELECT t.provider,t.provider_id,t.id,t.name,t.address,t.postal_code,t.city,
	       l.status,l.updated_at,l.address_hash,l.matched_label,l.match_score,
	       l.candidate_latitude,l.candidate_longitude,l.candidate_postal_code,l.candidate_city,l.candidate_type
	FROM schedule_snapshot snapshot
	JOIN theaters t ON t.generation_id=snapshot.version
	JOIN theater_locations l ON l.provider=t.provider AND l.provider_theater_id=t.provider_id
	WHERE snapshot.singleton=true AND l.status IN ('ambiguous','not_found')
	ORDER BY t.provider,t.provider_id,t.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("read pending theater locations failed")
	}
	defer rows.Close()
	items := make([]PendingLocation, 0)
	for rows.Next() {
		var item PendingLocation
		var label, candidatePostalCode, candidateCity, candidateType *string
		var score, candidateLatitude, candidateLongitude *float64
		if err := rows.Scan(&item.Provider, &item.ProviderTheaterID, &item.TheaterID, &item.Name, &item.Address, &item.PostalCode, &item.City, &item.Status, &item.UpdatedAt, &item.addressHash, &label, &score, &candidateLatitude, &candidateLongitude, &candidatePostalCode, &candidateCity, &candidateType); err != nil {
			return nil, fmt.Errorf("read pending theater locations failed")
		}
		if label != nil && score != nil {
			item.Suggestion = &ResolutionSuggestion{
				Label:      strings.TrimSpace(*label),
				Score:      *score,
				Latitude:   candidateLatitude,
				Longitude:  candidateLongitude,
				PostalCode: trimmedString(candidatePostalCode),
				City:       trimmedString(candidateCity),
				Type:       trimmedString(candidateType),
			}
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("read pending theater locations failed")
	}
	return items, nil
}

func (s *PostgresResolutionStore) AcceptSuggestion(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt, updatedAt time.Time) error {
	return s.resolve(ctx, provider, providerTheaterID, &expectedUpdatedAt, updatedAt, func(current *Location, hash string) (Location, bool, error) {
		if current == nil || current.Status != StatusAmbiguous && current.Status != StatusNotFound {
			return Location{}, false, ErrResolutionNotFound
		}
		suggestion := current.Suggestion
		if suggestion == nil || suggestion.Latitude == nil || suggestion.Longitude == nil || !validCoordinates(*suggestion.Latitude, *suggestion.Longitude) || current.AddressHash != hash {
			return Location{}, false, ErrResolutionConflict
		}
		return manualLocation(ManualPosition{Latitude: *suggestion.Latitude, Longitude: *suggestion.Longitude, Origin: OriginIGN}), true, nil
	})
}

func (s *PostgresResolutionStore) SetManual(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt *time.Time, position ManualPosition, updatedAt time.Time) error {
	if !position.valid() {
		return ErrResolutionInvalid
	}
	return s.resolve(ctx, provider, providerTheaterID, expectedUpdatedAt, updatedAt, func(*Location, string) (Location, bool, error) {
		return manualLocation(position), true, nil
	})
}

func (s *PostgresResolutionStore) Verify(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt, updatedAt time.Time) error {
	return s.resolve(ctx, provider, providerTheaterID, &expectedUpdatedAt, updatedAt, func(current *Location, hash string) (Location, bool, error) {
		if current == nil || current.Latitude == nil || current.Longitude == nil {
			return Location{}, false, ErrResolutionNotFound
		}
		if current.Status == StatusMatched && current.AddressHash != hash {
			// The site ignores a match found for another address: a person says
			// the point is right, so it becomes theirs.
			return manualLocation(ManualPosition{Latitude: *current.Latitude, Longitude: *current.Longitude, Origin: OriginIGN}), true, nil
		}
		return *current, false, nil
	})
}

func manualLocation(position ManualPosition) Location {
	return Location{Latitude: &position.Latitude, Longitude: &position.Longitude, Source: SourceManual, Status: StatusManual, Origin: position.Origin}
}

// resolve writes the position decided for one current cinema, confirmed now for
// its current address. decide also reports whether the public position changes,
// which makes the API reload its schedule.
func (s *PostgresResolutionStore) resolve(ctx context.Context, provider, providerTheaterID string, expectedUpdatedAt *time.Time, updatedAt time.Time, decide func(current *Location, hash string) (Location, bool, error)) error {
	if !ValidProviderTheaterID(provider, providerTheaterID) || expectedUpdatedAt != nil && expectedUpdatedAt.IsZero() || updatedAt.IsZero() {
		return ErrResolutionInvalid
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin theater location resolution failed")
	}
	defer rollback(tx)
	var version int64
	if err := tx.QueryRow(ctx, "SELECT version FROM theater_location_state WHERE singleton=true FOR UPDATE").Scan(&version); err != nil || version < 0 || version == math.MaxInt64 {
		return fmt.Errorf("read theater location version failed")
	}
	current, err := lockResolutionLocation(ctx, tx, provider, providerTheaterID)
	if err != nil {
		return err
	}
	var address, postalCode, city string
	err = tx.QueryRow(ctx, `SELECT t.address,t.postal_code,t.city
		FROM schedule_snapshot snapshot
		JOIN theaters t ON t.generation_id=snapshot.version
		WHERE snapshot.singleton=true AND t.provider=$1 AND t.provider_id=$2
		FOR SHARE OF snapshot,t`, provider, providerTheaterID).Scan(&address, &postalCode, &city)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrResolutionNotFound
	}
	if err != nil {
		return fmt.Errorf("read current theater before location resolution failed")
	}
	if (current == nil) != (expectedUpdatedAt == nil) || current != nil && !current.UpdatedAt.Equal(*expectedUpdatedAt) {
		return ErrResolutionConflict
	}
	hash := AddressHash(address, postalCode, city)
	location, published, err := decide(current, hash)
	if err != nil {
		return err
	}
	// The state row is locked: no other writer can insert this cinema meanwhile.
	command, err := tx.Exec(ctx, `INSERT INTO theater_locations (provider,provider_theater_id,latitude,longitude,source,matched_label,match_score,address_hash,status,updated_at,manual_origin,verified_at)
		VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10,NULLIF($11,''),$10)
		ON CONFLICT (provider,provider_theater_id) DO UPDATE SET latitude=EXCLUDED.latitude,longitude=EXCLUDED.longitude,source=EXCLUDED.source,matched_label=EXCLUDED.matched_label,match_score=EXCLUDED.match_score,
		address_hash=EXCLUDED.address_hash,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at,manual_origin=EXCLUDED.manual_origin,verified_at=EXCLUDED.verified_at,
		candidate_latitude=NULL,candidate_longitude=NULL,candidate_postal_code=NULL,candidate_city=NULL,candidate_type=NULL`,
		provider, providerTheaterID, location.Latitude, location.Longitude, location.Source, location.MatchedLabel, location.MatchScore, hash, string(location.Status), updatedAt.UTC(), string(location.Origin))
	if err != nil || command.RowsAffected() != 1 {
		return fmt.Errorf("write resolved theater location failed")
	}
	if published {
		if _, err := tx.Exec(ctx, "UPDATE theater_location_state SET version=$1 WHERE singleton=true", version+1); err != nil {
			return fmt.Errorf("advance theater location version failed")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit theater location resolution failed")
	}
	return nil
}

func lockResolutionLocation(ctx context.Context, tx pgx.Tx, provider, providerTheaterID string) (*Location, error) {
	var result Location
	var candidateLatitude, candidateLongitude *float64
	var addressHash, label, origin *string
	err := tx.QueryRow(ctx, `SELECT status,source,updated_at,latitude,longitude,address_hash,matched_label,match_score,manual_origin,candidate_latitude,candidate_longitude
		FROM theater_locations WHERE provider=$1 AND provider_theater_id=$2 FOR UPDATE`, provider, providerTheaterID).Scan(&result.Status, &result.Source, &result.UpdatedAt, &result.Latitude, &result.Longitude, &addressHash, &label, &result.MatchScore, &origin, &candidateLatitude, &candidateLongitude)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lock theater location for resolution failed")
	}
	result.AddressHash, result.MatchedLabel, result.Origin = value(addressHash), value(label), Origin(value(origin))
	if result.Status == StatusAmbiguous {
		result.Suggestion = &CandidateSuggestion{Latitude: candidateLatitude, Longitude: candidateLongitude}
	}
	return &result, nil
}

// Address reads the current address of a cinema.
func (s *PostgresResolutionStore) Address(ctx context.Context, provider, providerTheaterID string) (Theater, error) {
	theater := Theater{Provider: provider, ProviderID: providerTheaterID}
	err := s.pool.QueryRow(ctx, `SELECT t.address,t.postal_code,t.city
		FROM schedule_snapshot snapshot
		JOIN theaters t ON t.generation_id=snapshot.version
		WHERE snapshot.singleton=true AND t.provider=$1 AND t.provider_id=$2`, provider, providerTheaterID).Scan(&theater.Address, &theater.PostalCode, &theater.City)
	if errors.Is(err, pgx.ErrNoRows) {
		return Theater{}, ErrResolutionNotFound
	}
	if err != nil {
		return Theater{}, fmt.Errorf("read theater address failed")
	}
	return theater, nil
}

func trimmedString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}
