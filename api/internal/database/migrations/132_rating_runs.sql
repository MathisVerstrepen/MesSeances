-- Each pass of the rating worker over a site, for the admin page. A run without
-- an end is in progress, or was interrupted by a restart.
CREATE TABLE rating_runs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source text NOT NULL CHECK (source ~ '^[a-z][a-z0-9]{1,31}$'),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    outcome text CHECK (outcome IN ('succeeded', 'blocked', 'mass_loss', 'repeated_failures', 'timeout', 'failed')),
    -- Films to read, then those read so far by status.
    films integer NOT NULL DEFAULT 0 CHECK (films >= 0),
    rated integer NOT NULL DEFAULT 0 CHECK (rated >= 0),
    unrated integer NOT NULL DEFAULT 0 CHECK (unrated >= 0),
    not_found integer NOT NULL DEFAULT 0 CHECK (not_found >= 0),
    mismatch integer NOT NULL DEFAULT 0 CHECK (mismatch >= 0),
    failed integer NOT NULL DEFAULT 0 CHECK (failed >= 0),
    CHECK ((finished_at IS NULL) = (outcome IS NULL)),
    CHECK (finished_at >= started_at)
);
CREATE INDEX rating_runs_source_idx ON rating_runs (source, started_at DESC, id DESC);
