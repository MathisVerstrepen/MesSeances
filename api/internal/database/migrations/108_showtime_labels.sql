-- What a cinema adds to one session of a film: a visit of the film team, a
-- debate, a ciné-club, a relaxed screening or live music. NULL for ordinary
-- sessions, so existing rows are not rewritten; each source fills its labels at
-- its next publication.
ALTER TABLE showtimes
    ADD COLUMN labels text[],
    ADD CONSTRAINT showtimes_labels_check CHECK (
        labels IS NULL
        OR (
            cardinality(labels) BETWEEN 1 AND 5
            AND array_ndims(labels) = 1
            AND array_position(labels, NULL) IS NULL
            AND labels <@ ARRAY['film_team', 'debate', 'cine_club', 'relaxed', 'cine_concert']::text[]
        )
    );
