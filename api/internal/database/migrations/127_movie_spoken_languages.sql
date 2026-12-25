-- TMDB files many foreign-language co-productions under French, so the original
-- language alone cannot tell a film spoken in French. Keep the languages TMDB
-- lists as spoken; the nightly metadata refresh fills them.
ALTER TABLE movie_metadata_cache
    ADD COLUMN spoken_languages text[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT movie_metadata_cache_spoken_languages_check CHECK (
        cardinality(spoken_languages) <= 32
        AND array_position(spoken_languages, NULL) IS NULL
        AND array_to_string(spoken_languages, ' ') ~ '^([a-z]{2}( [a-z]{2})*)?$'
    );
