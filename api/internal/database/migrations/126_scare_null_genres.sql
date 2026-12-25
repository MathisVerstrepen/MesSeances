-- The SCARE programme writes a missing genre as the text "null". The connector
-- drops it since 2026-11-28, but its first syncs stored it as a genre, and a
-- source that publishes no genre keeps its stored one, so it never went away.
-- Remove it from the sources and from the pages that inherited it. The next
-- reconciliation gives such a page the genres of its other sources, if any.
UPDATE public_movie_sources
SET genres = array_remove(genres, 'null')
WHERE 'null' = ANY (genres);

UPDATE public_movies
SET genres = array_remove(genres, 'null'), updated_at = CURRENT_TIMESTAMP
WHERE 'null' = ANY (genres);
