ALTER TABLE movie_metadata_cache
    ADD COLUMN senscritique_id bigint,
    ADD CONSTRAINT movie_metadata_cache_senscritique_id_check CHECK (senscritique_id > 0);

-- Survives restarts, and lets one API replica claim each weekly run.
CREATE TABLE senscritique_sync_state (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    next_run_at timestamptz NOT NULL,
    last_success_at timestamptz
);

INSERT INTO senscritique_sync_state (next_run_at) VALUES (CURRENT_TIMESTAMP);
