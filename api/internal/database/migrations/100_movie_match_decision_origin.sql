ALTER TABLE movie_matches
    ADD COLUMN decision_origin varchar(16) NOT NULL DEFAULT 'automatic',
    ADD CONSTRAINT movie_matches_decision_origin_check
        CHECK (decision_origin IN ('automatic', 'admin'));

-- Only administrators reject. A matched ID outside the automatic candidates with
-- the review score 1 comes from a correction or a manual-ID approval. Approvals of
-- a listed candidate cannot be told apart and stay automatic.
UPDATE movie_matches SET decision_origin='admin'
WHERE status='rejected'
   OR (status='matched' AND score=1 AND NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(candidates) candidate
        WHERE candidate->>'id' = metadata_movie_id::text));
