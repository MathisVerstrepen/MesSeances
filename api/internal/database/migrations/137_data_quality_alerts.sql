-- What looks wrong in the published programme, for the admin page « Qualité des
-- données ». The API evaluates it in the background: an alert is closed once it
-- no longer applies, and a later return opens a new one.
CREATE TABLE data_quality_alerts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    check_key text NOT NULL CHECK (check_key ~ '^[a-z][a-z0-9_]{1,63}$'),
    -- Checks of one topic describe the same problem: only one is open at a time.
    topic text NOT NULL CHECK (topic ~ '^[a-z][a-z0-9_]{1,63}$'),
    theater_id varchar(128) NOT NULL CHECK (btrim(theater_id) <> ''),
    provider text NOT NULL REFERENCES providers (key),
    theater_name varchar(1024) NOT NULL,
    city varchar(256) NOT NULL,
    message text NOT NULL CHECK (btrim(message) <> ''),
    -- Showtimes concerned: the first alerts of a list touch the most.
    weight integer NOT NULL CHECK (weight >= 0),
    first_detected_at timestamptz NOT NULL,
    last_detected_at timestamptz NOT NULL,
    closed_at timestamptz,
    -- Whether it deserves a message, then when that message was accepted.
    notify boolean NOT NULL,
    notified_at timestamptz,
    CHECK (last_detected_at >= first_detected_at),
    CHECK (closed_at >= last_detected_at),
    CHECK (notified_at IS NULL OR notify)
);
CREATE UNIQUE INDEX data_quality_alerts_open_idx ON data_quality_alerts (check_key, theater_id) WHERE closed_at IS NULL;
CREATE INDEX data_quality_alerts_topic_idx ON data_quality_alerts (topic, theater_id, last_detected_at DESC);

-- « C'est normal »: hides the alerts of a cinema on one topic, until the last
-- day given, or as long as the problem keeps coming back.
CREATE TABLE data_quality_dismissals (
    topic text NOT NULL CHECK (topic ~ '^[a-z][a-z0-9_]{1,63}$'),
    theater_id varchar(128) NOT NULL CHECK (btrim(theater_id) <> ''),
    reason text NOT NULL CHECK (btrim(reason) <> '' AND char_length(reason) <= 200),
    until date,
    dismissed_at timestamptz NOT NULL,
    PRIMARY KEY (topic, theater_id)
);

-- The last evaluation. A check outside known_checks has never covered every
-- cinema: what it finds first was already there and notifies nobody.
CREATE TABLE data_quality_state (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    evaluated_at timestamptz,
    duration_ms integer CHECK (duration_ms >= 0),
    -- Cinemas that wait for the programme of the next cinema week.
    undetermined integer NOT NULL DEFAULT 0 CHECK (undetermined >= 0),
    schedule_version bigint NOT NULL DEFAULT 0 CHECK (schedule_version >= 0),
    known_checks text[] NOT NULL DEFAULT '{}'
);
INSERT INTO data_quality_state DEFAULT VALUES;
