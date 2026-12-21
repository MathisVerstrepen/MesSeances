-- Pages that are not ordinary films gain three categories next to hidden
-- sessions and activities (migrations 104 and 105): talks and on-site shows,
-- which leave film listings like activities, and special screenings (travel
-- film lectures, surprise films), which stay listed with films but have no
-- TMDB movie. Reconciliation classifies existing pages at the next
-- publication.
ALTER TABLE public_movies
    DROP CONSTRAINT public_movies_non_film_check,
    ADD CONSTRAINT public_movies_non_film_check CHECK (
        (non_film_category IS NULL AND non_film_kind IS NULL)
        OR (non_film_category = 'hidden' AND non_film_kind IN ('rental', 'closure', 'technical'))
        OR (non_film_category = 'activity'
            AND non_film_kind IN ('game', 'workshop', 'animation', 'exhibition', 'visit', 'meeting'))
        OR (non_film_category = 'talk' AND non_film_kind IN ('lecture', 'encounter'))
        OR (non_film_category = 'stage' AND non_film_kind IN ('show', 'comedy', 'hypnosis'))
        OR (non_film_category = 'screening' AND non_film_kind IN ('film_lecture', 'surprise'))
    );

ALTER TABLE public_movie_metadata_overrides
    DROP CONSTRAINT public_movie_metadata_overrides_non_film_valid,
    ADD CONSTRAINT public_movie_metadata_overrides_non_film_valid CHECK (
        (non_film_overridden OR non_film_category IS NULL AND non_film_kind IS NULL)
        AND (
            (non_film_category IS NULL AND non_film_kind IS NULL)
            OR (non_film_category = 'hidden' AND non_film_kind IN ('rental', 'closure', 'technical'))
            OR (non_film_category = 'activity'
                AND non_film_kind IN ('game', 'workshop', 'animation', 'exhibition', 'visit', 'meeting'))
            OR (non_film_category = 'talk' AND non_film_kind IN ('lecture', 'encounter'))
            OR (non_film_category = 'stage' AND non_film_kind IN ('show', 'comedy', 'hypnosis'))
            OR (non_film_category = 'screening' AND non_film_kind IN ('film_lecture', 'surprise'))
        )
    );

-- Accounts hide each of these page types on its own. The two special
-- screenings are chosen by kind, the others by category.
ALTER TABLE account_display_preferences
    DROP CONSTRAINT account_display_preferences_hidden_non_film_categories_check,
    ADD CONSTRAINT account_display_preferences_hidden_non_film_categories_check CHECK (
        cardinality(hidden_non_film_categories) <= 5
        AND hidden_non_film_categories <@ ARRAY['activity', 'talk', 'stage', 'film_lecture', 'surprise']::text[]
        AND array_position(hidden_non_film_categories, NULL) IS NULL
        AND (cardinality(hidden_non_film_categories) = 0 OR array_ndims(hidden_non_film_categories) = 1)
    );
