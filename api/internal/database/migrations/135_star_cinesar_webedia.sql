-- Three cinemas whose own site is a Webedia Movies Pro site, same keys as
-- migration 087; "name" in params replaces the name given by the site.
-- CinéSar (Sarrebourg) was missing: the SCARE open data lists it without a
-- cinema id. It is inserted disabled.
-- Le Star (Strasbourg) leaves SCARE, whose booking links lead to a page its new
-- site no longer has. It keeps its enabled state.
-- Le Star Saint-Exupéry (Strasbourg) leaves SCARE, whose rows date from autumn
-- 2025: its site announces a renovation from 2025-10-06 to 2027-09-30. It is
-- inserted disabled, to be enabled when the cinema reopens.
-- Existing webedia rows are left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params, enabled)
SELECT seeded.*, seeded.source_key = 'P0027' AND coalesce((SELECT enabled FROM sync_sources WHERE provider = 'scare' AND source_key = '8368801'), false)
FROM (VALUES
    ('webedia', 'W5740', 'CinéSar (Sarrebourg)', 'https://www.cinesar-sarrebourg.fr/', '353161', '{}'::jsonb),
    ('webedia', 'P0027', 'Le Star (Strasbourg)', 'https://cinema-star.com/', '368801', '{"name": "Le Star"}'::jsonb),
    ('webedia', 'P0025', 'Le Star Saint-Exupéry (Strasbourg)', 'https://cinema-star.com/', '369781', '{"name": "Le Star Saint-Exupéry"}'::jsonb)
) AS seeded (provider, source_key, name, website, cnc_id, params)
ON CONFLICT (provider, source_key) DO NOTHING;

DELETE FROM sync_sources WHERE provider = 'scare' AND source_key IN ('8368801', '8369781');

-- Le Star changes identity: accounts that chose it keep it.
UPDATE account_theater_preferences
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-8368801' THEN 'webedia-P0027' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-8368801' = ANY (theater_ids);

UPDATE account_activity_hidden_theaters
SET revision = revision + 1,
    theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-8368801' THEN 'webedia-P0027' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-8368801' = ANY (theater_ids);

UPDATE account_notification_rules
SET theater_ids = ARRAY(SELECT DISTINCT CASE WHEN id = 'scare-8368801' THEN 'webedia-P0027' ELSE id END COLLATE "C" FROM unnest(theater_ids) AS ids(id) ORDER BY 1)
WHERE 'scare-8368801' = ANY (theater_ids);

-- Webedia publishes its coming sessions under new identities: statistics must
-- not count both.
UPDATE screening_history_showtimes
SET withdrawn = true
WHERE provider = 'scare' AND theater_id = 'scare-8368801' AND start_time > now() AND NOT withdrawn;
