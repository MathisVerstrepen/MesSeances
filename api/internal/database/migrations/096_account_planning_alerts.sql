-- Personal planning alerts: reminders before planned showtimes, showtimes
-- the cinema dropped or moved, and a morning summary of the day. They are
-- notification rules without cinema scope; their inbox entries carry a copy
-- of what they announce instead of journal film and cinema references.
ALTER TABLE account_notification_rules
    ADD COLUMN lead_minutes integer CHECK (lead_minutes BETWEEN 5 AND 10080),
    DROP CONSTRAINT account_notification_rules_kind_check,
    ADD CONSTRAINT account_notification_rules_kind_check
        CHECK (kind IN ('cinema_activity', 'watchlist_screening', 'director_screening', 'planning_reminder', 'planning_change', 'planning_summary')),
    DROP CONSTRAINT account_notification_rules_theater_scope_check,
    ADD CONSTRAINT account_notification_rules_theater_scope_check
        CHECK (theater_scope IN ('followed', 'preferred', 'custom', 'none')),
    ADD CONSTRAINT account_notification_rules_planning_check
        CHECK ((kind IN ('planning_reminder', 'planning_change', 'planning_summary')) = (theater_scope = 'none')),
    ADD CONSTRAINT account_notification_rules_lead_check
        CHECK ((kind = 'planning_reminder') = (lead_minutes IS NOT NULL));

ALTER TABLE account_notifications
    ADD COLUMN planning jsonb CHECK (jsonb_typeof(planning) = 'object'),
    ADD COLUMN dedupe_key text CHECK (char_length(dedupe_key) BETWEEN 1 AND 200),
    DROP CONSTRAINT account_notifications_kind_check,
    ADD CONSTRAINT account_notifications_kind_check
        CHECK (kind IN ('cinema_activity', 'watchlist_screening', 'director_screening', 'planning_reminder', 'planning_change', 'planning_summary')),
    DROP CONSTRAINT account_notifications_movie_ids_check,
    ADD CONSTRAINT account_notifications_movie_ids_check
        CHECK (cardinality(movie_ids) <= 1000 AND array_position(movie_ids, NULL::bigint) IS NULL
            AND (cardinality(movie_ids) = 0 OR array_ndims(movie_ids) = 1)),
    DROP CONSTRAINT account_notifications_theater_ids_check,
    ADD CONSTRAINT account_notifications_theater_ids_check
        CHECK (account_theater_ids_valid(theater_ids)),
    DROP CONSTRAINT account_notifications_last_event_id_check,
    ADD CONSTRAINT account_notifications_last_event_id_check CHECK (last_event_id >= 0),
    DROP CONSTRAINT account_notifications_check3,
    ADD CONSTRAINT account_notifications_check3
        CHECK (kind IN ('cinema_activity', 'planning_reminder', 'planning_change', 'planning_summary') OR movie_ids = ARRAY[public_movie_id]),
    -- Journal entries keep their film, cinema and event references; planning
    -- entries have none and carry their payload and once-only key instead.
    ADD CONSTRAINT account_notifications_planning_entry_check CHECK (
        CASE WHEN kind IN ('planning_reminder', 'planning_change', 'planning_summary')
            THEN planning IS NOT NULL AND dedupe_key IS NOT NULL AND cardinality(movie_ids) = 0
                AND cardinality(theater_ids) = 0 AND last_event_id = 0
            ELSE planning IS NULL AND dedupe_key IS NULL AND cardinality(movie_ids) >= 1
                AND cardinality(theater_ids) > 0 AND last_event_id > 0
        END);
CREATE UNIQUE INDEX account_notifications_planning_once_idx
    ON account_notifications (account_id, rule_id, dedupe_key) WHERE dedupe_key IS NOT NULL;
