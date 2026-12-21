-- An administrator corrects the non-film class of a page (migration 104): a
-- forced film (both columns NULL) or another class. Like the other metadata overrides, it wins
-- over reconciliation's class, survives later publications and follows
-- merged pages.
ALTER TABLE public_movie_metadata_overrides
    ADD COLUMN non_film_category varchar(16),
    ADD COLUMN non_film_kind varchar(16),
    ADD COLUMN non_film_overridden boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT public_movie_metadata_overrides_non_film_valid CHECK (
        (non_film_overridden OR non_film_category IS NULL AND non_film_kind IS NULL)
        AND (
            (non_film_category IS NULL AND non_film_kind IS NULL)
            OR (non_film_category = 'hidden' AND non_film_kind IN ('rental', 'closure', 'technical'))
            OR (non_film_category = 'activity'
                AND non_film_kind IN ('game', 'workshop', 'animation', 'exhibition', 'visit', 'meeting'))
        )
    ),
    DROP CONSTRAINT public_movie_metadata_overrides_has_active_field,
    ADD CONSTRAINT public_movie_metadata_overrides_has_active_field CHECK (
        title_overridden OR runtime_minutes_overridden OR release_date_overridden OR genres_overridden OR
        overview_overridden OR poster_url_overridden OR backdrop_url_overridden OR
        trailer_vf_youtube_key_overridden OR trailer_vo_youtube_key_overridden OR non_film_overridden
    );
