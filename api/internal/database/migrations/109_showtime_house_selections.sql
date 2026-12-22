-- `labels` now also carries the house selections of the chains: « UGC Culte »,
-- « Kultissime »… The application knows the accepted values and validates them
-- before each publication, so the database only checks their shape and a new
-- selection needs no migration.
ALTER TABLE showtimes
    DROP CONSTRAINT showtimes_labels_check,
    ADD CONSTRAINT showtimes_labels_check CHECK (
        labels IS NULL
        OR (
            cardinality(labels) BETWEEN 1 AND 10
            AND array_ndims(labels) = 1
            AND array_position(labels, NULL) IS NULL
            AND array_to_string(labels, ' ') ~ '^[a-z][a-z0-9_]*( [a-z][a-z0-9_]*)*$'
        )
    );
