-- Ratings read on other sites, one row per site and audience, never combined.
CREATE TABLE movie_ratings (
    tmdb_id bigint NOT NULL CHECK (tmdb_id > 0),
    source text NOT NULL CHECK (source ~ '^[a-z][a-z0-9]{1,31}$'),
    kind text NOT NULL CHECK (kind IN ('press', 'audience')),
    score numeric(5,2) NOT NULL,
    scale smallint NOT NULL CHECK (scale > 0),
    rating_count integer NOT NULL CHECK (rating_count > 0),
    -- Press: [{"outlet": "Le Monde", "score": 4}]. Audience: votes for each
    -- score, from 1 to scale. Null when the site does not tell.
    breakdown jsonb CHECK (jsonb_typeof(breakdown) = 'array'),
    observed_at timestamptz NOT NULL,
    PRIMARY KEY (tmdb_id, source, kind),
    CHECK (score > 0 AND score <= scale)
);

-- Last check of each film on each site, which plans the next one.
CREATE TABLE movie_rating_checks (
    tmdb_id bigint NOT NULL CHECK (tmdb_id > 0),
    source text NOT NULL CHECK (source ~ '^[a-z][a-z0-9]{1,31}$'),
    site_id text NOT NULL CHECK (octet_length(site_id) BETWEEN 1 AND 255),
    status text NOT NULL CHECK (status IN ('rated', 'unrated', 'not_found', 'mismatch', 'failed')),
    checked_at timestamptz NOT NULL,
    next_check_at timestamptz NOT NULL,
    PRIMARY KEY (tmdb_id, source)
);

-- Survives restarts, and lets one API replica claim each run of a site. Rows
-- are created by the worker.
CREATE TABLE rating_source_state (
    source text PRIMARY KEY CHECK (source ~ '^[a-z][a-z0-9]{1,31}$'),
    next_run_at timestamptz NOT NULL,
    last_success_at timestamptz
);

-- Ratings an account counts differently in the average shown on film pages.
-- No row: the rating counts like the others.
CREATE TABLE account_rating_weights (
    account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    rating text NOT NULL CHECK (rating ~ '^[a-z][a-z0-9_]{1,63}$'),
    weight text NOT NULL CHECK (weight IN ('ignored', 'half', 'double')),
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, rating)
);
