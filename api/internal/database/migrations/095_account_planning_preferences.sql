-- View the personal planning opens with when a link names none. A missing
-- row means the week view.
CREATE TABLE account_planning_preferences (
    account_id bigint PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    default_view text NOT NULL DEFAULT 'semaine' CHECK (default_view IN ('jour', 'semaine', 'mois')),
    updated_at timestamptz NOT NULL
);
