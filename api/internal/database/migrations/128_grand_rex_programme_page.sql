-- Le Grand Rex is read from its ticketing funnel, whose session labels rarely
-- name the auditorium or the projection format. Its site also publishes a
-- "seances/" page with both for the coming days: "programme_page" makes the
-- connector read it to complete the funnel's sessions.
UPDATE sync_sources
SET params = params || '{"programme_page": true}'::jsonb,
    updated_at = now()
WHERE provider = 'cotecine' AND source_key = '577';
