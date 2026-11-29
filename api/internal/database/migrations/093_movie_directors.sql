-- TMDB directors of cached movies, and private alerts for new screenings of a
-- director's films. Directors are TMDB people identified by their person ID;
-- the name is display metadata refreshed with the movie metadata.
CREATE FUNCTION movie_directors_valid(value jsonb)
RETURNS boolean
LANGUAGE sql
IMMUTABLE
STRICT
AS $$
    SELECT jsonb_typeof(value) = 'array'
       AND jsonb_array_length(value) <= 16
       AND NOT EXISTS (
           SELECT 1 FROM jsonb_array_elements(value) AS director(item)
           WHERE jsonb_typeof(director.item) <> 'object'
              OR jsonb_typeof(director.item->'id') <> 'number'
              OR jsonb_typeof(director.item->'name') <> 'string'
              OR (director.item->>'id') !~ '^[1-9][0-9]{0,17}$'
              OR btrim(director.item->>'name') = ''
              OR length(director.item->>'name') > 256
       )
$$;

ALTER TABLE movie_metadata_cache
    ADD COLUMN directors jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD CONSTRAINT movie_metadata_cache_directors_check CHECK (movie_directors_valid(directors));

ALTER TABLE account_notification_rules
    DROP CONSTRAINT account_notification_rules_kind_check,
    ADD CONSTRAINT account_notification_rules_kind_check
        CHECK (kind IN ('cinema_activity', 'watchlist_screening', 'director_screening')),
    ADD COLUMN director_id bigint CHECK (director_id > 0),
    ADD COLUMN director_name text CHECK (btrim(director_name) <> '' AND length(director_name) <= 256),
    ADD CONSTRAINT account_notification_rules_director_check
        CHECK ((kind = 'director_screening') = (director_id IS NOT NULL) AND (director_id IS NULL) = (director_name IS NULL));

CREATE INDEX account_notification_rules_director_idx ON account_notification_rules (director_id) WHERE director_id IS NOT NULL;

ALTER TABLE account_notifications
    DROP CONSTRAINT account_notifications_kind_check,
    ADD CONSTRAINT account_notifications_kind_check
        CHECK (kind IN ('cinema_activity', 'watchlist_screening', 'director_screening')),
    DROP CONSTRAINT account_notifications_check2,
    ADD CONSTRAINT account_notifications_public_movie_check
        CHECK ((kind IN ('watchlist_screening', 'director_screening')) = (public_movie_id IS NOT NULL)),
    ADD COLUMN director_id bigint CHECK (director_id > 0),
    ADD COLUMN director_name text CHECK (btrim(director_name) <> '' AND length(director_name) <= 256),
    ADD CONSTRAINT account_notifications_director_check
        CHECK ((kind = 'director_screening') = (director_id IS NOT NULL) AND (director_id IS NULL) = (director_name IS NULL));

CREATE UNIQUE INDEX account_notifications_director_once_idx ON account_notifications (account_id, rule_id, public_movie_id) WHERE kind = 'director_screening';

ALTER TABLE account_rate_limits DROP CONSTRAINT account_rate_limits_purpose_check;
ALTER TABLE account_rate_limits ADD CONSTRAINT account_rate_limits_purpose_check CHECK (
    purpose IN ('login', 'verification_send', 'reset_send', 'step_up', 'google_start', 'token_confirm', 'username', 'email_change', 'avatar_write', 'avatar_import', 'watchlist_write', 'watchlist_search', 'watchlist_import', 'watchlist_release_fetch', 'notification_test', 'director_search')
);
