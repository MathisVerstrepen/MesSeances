-- Private personal planning: showtimes an account plans to attend and the
-- hours it marks as unavailable. Showtimes are copied from the published
-- schedule when added, so an entry outlives its schedule generation.
CREATE TABLE account_planning_items (
    account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    id bigint GENERATED ALWAYS AS IDENTITY UNIQUE CHECK (id > 0),
    theater_id text NOT NULL CHECK (theater_id COLLATE "C" ~ '^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$'),
    showtime_id text NOT NULL CHECK (showtime_id COLLATE "C" ~ '^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$'),
    provider text NOT NULL CHECK (provider COLLATE "C" ~ '^[a-z][a-z0-9]{1,31}$'),
    theater_provider text NOT NULL CHECK (theater_provider COLLATE "C" ~ '^[a-z][a-z0-9]{1,31}$'),
    theater_slug text NOT NULL CHECK (char_length(theater_slug) BETWEEN 1 AND 256),
    theater_name text NOT NULL CHECK (char_length(theater_name) BETWEEN 1 AND 1024),
    city text NOT NULL CHECK (char_length(city) <= 256),
    city_slug text NOT NULL CHECK (char_length(city_slug) <= 256),
    public_movie_id bigint CHECK (public_movie_id > 0),
    movie_slug text NOT NULL CHECK (char_length(movie_slug) BETWEEN 1 AND 256),
    movie_title text NOT NULL CHECK (char_length(movie_title) BETWEEN 1 AND 1024),
    movie_original_language text CHECK (char_length(movie_original_language) BETWEEN 1 AND 16),
    movie_runtime_minutes integer NOT NULL CHECK (movie_runtime_minutes >= 0),
    service_date date NOT NULL,
    start_time timestamptz NOT NULL,
    end_time timestamptz NOT NULL CHECK (end_time >= start_time),
    estimated_end_time timestamptz CHECK (estimated_end_time >= start_time),
    estimated_end_ads_minutes integer CHECK (estimated_end_ads_minutes >= 0),
    language text NOT NULL CHECK (char_length(language) <= 16),
    format text NOT NULL CHECK (char_length(format) BETWEEN 1 AND 16),
    room text NOT NULL CHECK (char_length(room) <= 256),
    booking_url text CHECK (char_length(booking_url) BETWEEN 1 AND 4096),
    poster_url text CHECK (char_length(poster_url) BETWEEN 1 AND 4096),
    backdrop_url text CHECK (char_length(backdrop_url) BETWEEN 1 AND 4096),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, id),
    UNIQUE (account_id, theater_id, showtime_id),
    CHECK ((estimated_end_time IS NULL) = (estimated_end_ads_minutes IS NULL))
);
CREATE INDEX account_planning_items_start_idx ON account_planning_items (account_id, start_time);

-- Unavailable hours, in Europe/Paris wall-clock minutes. A block applies
-- either on one date or every week on the days of its ISO weekday mask
-- (bit 0 = Monday ... bit 6 = Sunday).
CREATE TABLE account_planning_blocks (
    account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    id bigint GENERATED ALWAYS AS IDENTITY UNIQUE CHECK (id > 0),
    label text NOT NULL CHECK (char_length(label) <= 60 AND label = btrim(label)),
    start_minute smallint NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    end_minute smallint NOT NULL CHECK (end_minute BETWEEN 1 AND 1440),
    block_date date,
    weekdays smallint NOT NULL DEFAULT 0 CHECK (weekdays BETWEEN 0 AND 127),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL CHECK (updated_at >= created_at),
    PRIMARY KEY (account_id, id),
    CHECK (end_minute > start_minute),
    CHECK ((block_date IS NULL) <> (weekdays = 0))
);
