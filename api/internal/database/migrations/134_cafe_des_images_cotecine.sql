-- The SCARE programme of Le Café des Images (Hérouville-Saint-Clair) has been
-- frozen since October 2026: only events entered long ahead are left in it. The
-- cinema sells every session through a Cotecine ticketing funnel, so it moves
-- to that connector with the CNC establishment number and enabled state of its
-- SCARE row, which is then deleted. "name" replaces the name of the funnel,
-- "Le Café des Images Herouville". Without a SCARE row it is inserted disabled;
-- an existing Cotecine row is left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params, enabled)
SELECT seeded.*, coalesce((SELECT enabled FROM sync_sources WHERE provider = 'scare' AND source_key = '1854'), false)
FROM (VALUES
    ('cotecine', '1904', 'Café des Images (Hérouville-Saint-Clair)', 'https://cafedesimages-vad.cotecine.fr/', '195741', '{"name": "Café des Images", "address": "4 square du Théâtre", "postal_code": "14200", "city": "Hérouville-Saint-Clair", "mode": "ticketing"}'::jsonb)
) AS seeded
ON CONFLICT (provider, source_key) DO NOTHING;

DELETE FROM sync_sources WHERE provider = 'scare' AND source_key = '1854';

-- The cinema changes identity: accounts that chose it keep it.
UPDATE account_theater_preferences
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-1854' THEN 'cotecine-1904' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-1854' = ANY (theater_ids);

UPDATE account_activity_hidden_theaters
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-1854' THEN 'cotecine-1904' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-1854' = ANY (theater_ids);

UPDATE account_notification_rules
SET theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-1854' THEN 'cotecine-1904' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-1854' = ANY (theater_ids);

-- No SCARE publication will list its coming sessions again, and Cotecine
-- publishes them under new identities: statistics must not count both.
UPDATE screening_history_showtimes
SET withdrawn = true
WHERE provider = 'scare' AND theater_id = 'scare-1854' AND start_time > now() AND NOT withdrawn;
