-- Le Luxor (Oloron-Sainte-Marie) leaves SCARE, whose programme gives its UTC
-- times as French ones: every session was published one hour early, two in
-- summer. Its own site is a Webedia Movies Pro site, same keys as migration
-- 087; "name" in params replaces the name given by the site, "Cinema Luxor".
-- It keeps the enabled state of its SCARE row, which is then deleted. Without a
-- SCARE row it is inserted disabled; an existing webedia row is left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params, enabled)
SELECT seeded.*, coalesce((SELECT enabled FROM sync_sources WHERE provider = 'scare' AND source_key = '4297122'), false)
FROM (VALUES
    ('webedia', 'P1009', 'Le Luxor (Oloron-Sainte-Marie)', 'https://www.leluxor.fr/', '297122', '{"name": "Le Luxor"}'::jsonb)
) AS seeded
ON CONFLICT (provider, source_key) DO NOTHING;

DELETE FROM sync_sources WHERE provider = 'scare' AND source_key = '4297122';

-- The cinema changes identity: accounts that chose it keep it.
UPDATE account_theater_preferences
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-4297122' THEN 'webedia-P1009' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-4297122' = ANY (theater_ids);

UPDATE account_activity_hidden_theaters
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-4297122' THEN 'webedia-P1009' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-4297122' = ANY (theater_ids);

UPDATE account_notification_rules
SET theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-4297122' THEN 'webedia-P1009' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-4297122' = ANY (theater_ids);

-- Webedia publishes the sessions again under new identities: statistics must
-- not count both. It lists the whole current day, sessions already started
-- included, so the condition is the day and not "start_time > now()", which
-- would also be one hour off here. Sessions of earlier days stay counted.
UPDATE screening_history_showtimes
SET withdrawn = true
WHERE provider = 'scare' AND theater_id = 'scare-4297122'
  AND service_date >= (now() AT TIME ZONE 'Europe/Paris')::date AND NOT withdrawn;

-- Migration 135 withdrew only the sessions of Le Star (Strasbourg) still to
-- start, so those already started that day are counted under both identities.
-- Withdraw a SCARE session when Webedia has one at the same time.
UPDATE screening_history_showtimes old
SET withdrawn = true
WHERE old.provider = 'scare' AND old.theater_id = 'scare-8368801' AND NOT old.withdrawn
  AND EXISTS (
    SELECT 1 FROM screening_history_showtimes moved
    WHERE moved.provider = 'webedia' AND moved.theater_id = 'webedia-P0027'
      AND moved.service_date = old.service_date AND moved.start_time = old.start_time AND NOT moved.withdrawn
  );
