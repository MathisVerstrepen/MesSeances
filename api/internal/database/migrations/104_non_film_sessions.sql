-- Chains publish room rentals, closures, box-office entries and activities
-- (games, workshops, visits…) as if they were films. Public movie
-- reconciliation classifies each page from its source titles (package
-- nonfilm): hidden pages never reach the public programme; activity pages
-- stay on cinema pages but leave film listings, slot search and cinema
-- activity. A page with a confirmed TMDB movie is always a film. Existing
-- pages are classified by the next reconciliation.
ALTER TABLE public_movies
    ADD COLUMN non_film_category varchar(16),
    ADD COLUMN non_film_kind varchar(16),
    ADD CONSTRAINT public_movies_non_film_check CHECK (
        (non_film_category IS NULL AND non_film_kind IS NULL)
        OR (non_film_category = 'hidden' AND non_film_kind IN ('rental', 'closure', 'technical'))
        OR (non_film_category = 'activity'
            AND non_film_kind IN ('game', 'workshop', 'animation', 'exhibition', 'visit', 'meeting'))
    );

-- An account removes categories of non-film sessions from its views. Only
-- activities can be removed for now. A missing row hides nothing.
CREATE TABLE account_display_preferences (
    account_id bigint PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    hidden_non_film_categories text[] NOT NULL CHECK (
        cardinality(hidden_non_film_categories) <= 1
        AND hidden_non_film_categories <@ ARRAY['activity']::text[]
        AND array_position(hidden_non_film_categories, NULL) IS NULL
        AND (cardinality(hidden_non_film_categories) = 0 OR array_ndims(hidden_non_film_categories) = 1)
    ),
    updated_at timestamptz NOT NULL
);
