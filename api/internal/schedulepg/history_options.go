package schedulepg

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
	"messeances/api/internal/schedule"
)

var historyOptionsCTE = historyCanonicalCTE + `, inventory AS MATERIALIZED (
 SELECT 'city' kind,city_slug value,min(city_name COLLATE "C") label,min(city_name COLLATE "C") sort_label,
 jsonb_build_object('slug',city_slug,'name',min(city_name COLLATE "C")) item FROM theaters GROUP BY city_slug
 UNION ALL SELECT 'theater',id,name||' ('||city_name||')',name,
 jsonb_build_object('id',id,'slug',slug,'name',name,'city',city_name,'city_slug',city_slug,'chain',provider,'passes',passes) FROM theaters
 UNION ALL SELECT 'genre',value,CASE WHEN value='unknown' THEN 'Non renseigné' ELSE min(label COLLATE "C") END,
 CASE WHEN value='unknown' THEN 'Non renseigné' ELSE min(label COLLATE "C") END,
 jsonb_build_object('value',value,'label',CASE WHEN value='unknown' THEN 'Non renseigné' ELSE min(label COLLATE "C") END) FROM movie_genres GROUP BY value
 UNION ALL SELECT DISTINCT 'pass',p,p,p,to_jsonb(p) FROM theaters CROSS JOIN LATERAL unnest(passes) p
)`

const historyOptionOrderSQL = `lower(btrim(sort_label,` + historyWhitespace + `) COLLATE pg_catalog.pg_c_utf8) COLLATE "C",value COLLATE "C"`

var historyOptionsSQL = historyOptionsCTE + `, matches AS MATERIALIZED (
 SELECT value,label FROM inventory WHERE kind=$1 AND ($2='' OR strpos(lower(label COLLATE pg_catalog.pg_c_utf8),$2)>0 OR strpos(lower(value COLLATE pg_catalog.pg_c_utf8),$2)>0)
 ORDER BY ` + historyOptionOrderSQL + ` LIMIT 101
), selected AS (
 SELECT value,label FROM inventory WHERE kind=$1 AND value=ANY($3::text[]) ORDER BY array_position($3,value) LIMIT 50
)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(m) FROM (SELECT * FROM matches LIMIT 100) m),'[]'),
 'selected',coalesce((SELECT jsonb_agg(s) FROM selected s),'[]'),'has_more',(SELECT count(*)>100 FROM matches))`

func (s *Store) HistoryOptions(ctx context.Context, query schedule.HistoryOptionsQuery) (schedule.HistoryOptions, error) {
	query, err := schedule.NormalizeHistoryOptionsQuery(query)
	if err != nil {
		return schedule.HistoryOptions{}, err
	}
	var result schedule.HistoryOptions
	err = s.historyRead(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.verifiedHistory(ctx, tx); err != nil {
			return err
		}
		var data []byte
		if err := tx.QueryRow(ctx, historyOptionsSQL, query.Kind, query.Q, query.Selected).Scan(&data); err != nil {
			return err
		}
		return decodeHistoryJSON(data, &result)
	})
	if err != nil {
		return schedule.HistoryOptions{}, err
	}
	return result, nil
}

// historyOptionLimit bounds each listed option kind. Selected values stay
// listed beyond it.
const historyOptionLimit = 100

// historyOptionInventory lists every filter option in display order. It only
// depends on the history revision, and is shared between requests: never
// modify it.
type historyOptionInventory struct {
	Options schedule.StatisticsOptions `json:"options"`
}

func (s *Store) historyOptionInventory(ctx context.Context, tx pgx.Tx, verified historyVerified) (*historyOptionInventory, error) {
	if verified.options != nil {
		return verified.options, nil
	}
	var data []byte
	if err := tx.QueryRow(ctx, historyOptionInventorySQL).Scan(&data); err != nil {
		return nil, err
	}
	verified.options = new(historyOptionInventory)
	if err := decodeHistoryJSON(data, verified.options); err != nil {
		return nil, err
	}
	s.historyVerified.Store(&verified)
	return verified.options, nil
}

// selection returns the options listed for one request.
func (i *historyOptionInventory) selection(query schedule.StatisticsQuery) (schedule.StatisticsOptions, schedule.HistoryOptionLimits) {
	all := i.Options
	return schedule.StatisticsOptions{
			Cities:    listedHistoryOptions(all.Cities, func(city schedule.City) bool { return slices.Contains(query.City, city.Slug) }),
			Theaters:  listedHistoryOptions(all.Theaters, func(theater schedule.StatisticsTheaterOption) bool { return slices.Contains(query.Theater, theater.ID) }),
			Genres:    listedHistoryOptions(all.Genres, func(genre schedule.StatisticsGenreOption) bool { return genre.Value == query.Genre }),
			Passes:    listedHistoryOptions(all.Passes, func(pass string) bool { return pass == query.Pass }),
			Chains:    slices.Clone(all.Chains),
			Languages: slices.Clone(all.Languages),
			Formats:   slices.Clone(all.Formats),
		}, schedule.HistoryOptionLimits{
			Cities:   len(all.Cities) > historyOptionLimit,
			Theaters: len(all.Theaters) > historyOptionLimit,
			Genres:   len(all.Genres) > historyOptionLimit,
			Passes:   len(all.Passes) > historyOptionLimit,
		}
}

func listedHistoryOptions[T any](all []T, selected func(T) bool) []T {
	listed := slices.Clone(all[:min(len(all), historyOptionLimit)])
	for _, option := range all[len(listed):] {
		if selected(option) {
			listed = append(listed, option)
		}
	}
	return listed
}

var historyOptionInventorySQL = historyOptionsCTE + `, observed AS MATERIALIZED (
 SELECT DISTINCT ` + historyEffectiveLanguageSQL + ` language,
 CASE WHEN h.format IN ('2D','3D','IMAX','DOLBY','SCREENX','LASER_ULTRA','4DX','ICE','INFINITY_VISION') THEN h.format ELSE 'unknown' END format
 FROM screening_statistics_memberships h JOIN source_movies s USING(provider,movie_provider_id)
)
SELECT jsonb_build_object('options',jsonb_build_object(
 'cities',coalesce((SELECT jsonb_agg(item ORDER BY ` + historyOptionOrderSQL + `) FROM inventory WHERE kind='city'),'[]'),
 'theaters',coalesce((SELECT jsonb_agg(item ORDER BY ` + historyOptionOrderSQL + `) FROM inventory WHERE kind='theater'),'[]'),
 'genres',coalesce((SELECT jsonb_agg(item ORDER BY ` + historyOptionOrderSQL + `) FROM inventory WHERE kind='genre'),'[]'),
 'passes',coalesce((SELECT jsonb_agg(item ORDER BY ` + historyOptionOrderSQL + `) FROM inventory WHERE kind='pass'),'[]'),
 'chains',coalesce((SELECT jsonb_agg(chain ORDER BY chain) FROM (SELECT DISTINCT ` + historyPublicChainSQL + ` chain FROM theaters t) c),'[]'),
 'languages',coalesce((SELECT jsonb_agg(language ORDER BY language) FROM (SELECT DISTINCT language FROM observed) l),'[]'),
 'formats',coalesce((SELECT jsonb_agg(format ORDER BY format) FROM (SELECT DISTINCT format FROM observed) f),'[]')))`
