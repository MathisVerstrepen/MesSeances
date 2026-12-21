-- Between showing and hiding a page type, an account can reduce it: its
-- sessions stay on each cinema's own page and leave every other listing. A
-- type is hidden or reduced, never both.
ALTER TABLE account_display_preferences
    ADD COLUMN reduced_non_film_categories text[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT account_display_preferences_reduced_non_film_categories_check CHECK (
        cardinality(reduced_non_film_categories) <= 5
        AND reduced_non_film_categories <@ ARRAY['activity', 'talk', 'stage', 'film_lecture', 'surprise']::text[]
        AND array_position(reduced_non_film_categories, NULL) IS NULL
        AND (cardinality(reduced_non_film_categories) = 0 OR array_ndims(reduced_non_film_categories) = 1)
        AND NOT reduced_non_film_categories && hidden_non_film_categories
    );
