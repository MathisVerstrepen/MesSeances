-- The personal planning gains a 3-day view (today and the next two days by
-- default), which can also be the view it opens with.
ALTER TABLE account_planning_preferences
    DROP CONSTRAINT account_planning_preferences_default_view_check,
    ADD CONSTRAINT account_planning_preferences_default_view_check
        CHECK (default_view IN ('jour', '3-jours', 'semaine', 'mois'));
