-- Two cinemas whose own site is a Webedia Movies Pro site, same keys as
-- migration 087. CinéSar (Sarrebourg) was missing: the SCARE open data lists it
-- without a cinema id. Le Star Saint-Exupéry (Strasbourg) leaves SCARE, whose
-- rows date from autumn 2025: its site announces a renovation from 2025-10-06 to
-- 2027-09-30, so its row is to be enabled when the cinema reopens. Rows are
-- inserted disabled; existing rows are left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('webedia', 'W5740', 'CinéSar (Sarrebourg)', 'https://www.cinesar-sarrebourg.fr/', '353161', '{}'::jsonb),
    ('webedia', 'P0025', 'Le Star Saint-Exupéry (Strasbourg)', 'https://cinema-star.com/', '369781', '{}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;

DELETE FROM sync_sources WHERE provider = 'scare' AND source_key = '8369781';
