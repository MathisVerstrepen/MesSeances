-- Followed cinemas become the account's selected cinemas (the /cinemas
-- selection in account_theater_preferences) minus the cinemas whose activity
-- the account hides, so a newly selected cinema is followed by default. The
-- separate follow list is replaced by this hidden list.
CREATE TABLE account_activity_hidden_theaters (
    account_id bigint PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
    theater_ids text[] NOT NULL CHECK (account_theater_ids_valid(theater_ids))
);

-- An account that followed cinemas keeps following exactly those still
-- selected: its other selected cinemas are hidden. An empty follow list was
-- no choice of cinemas, so everything selected becomes followed. The revision
-- carries over the follow revision, so the combined revision a client last saw
-- never goes backwards. Followed cinemas outside the selection are dropped.
INSERT INTO account_activity_hidden_theaters (account_id, revision, theater_ids)
SELECT f.account_id, f.revision,
    CASE WHEN cardinality(f.theater_ids) = 0 THEN '{}'::text[]
    ELSE ARRAY(
        SELECT selected.id FROM unnest(coalesce(p.theater_ids, '{}'::text[])) AS selected(id)
        WHERE selected.id <> ALL (f.theater_ids)
        ORDER BY selected.id COLLATE "C"
    ) END
FROM account_theater_follows f
LEFT JOIN account_theater_preferences p ON p.account_id = f.account_id;

-- Hiding a cinema only affects the activity feed, not alerts, so the
-- "followed cinemas" alert scope goes away. Its rules keep matching the same
-- cinemas as a custom list; a rule whose follow list was empty or longer than
-- a custom list allows covers the selection instead.
UPDATE account_notification_rules r
SET theater_scope = CASE WHEN cardinality(f.ids) BETWEEN 1 AND 64 THEN 'custom' ELSE 'preferred' END,
    theater_ids = CASE WHEN cardinality(f.ids) BETWEEN 1 AND 64 THEN f.ids ELSE '{}'::text[] END
FROM (
    SELECT rule.id, ARRAY(
        SELECT followed.id FROM account_theater_follows follows
        CROSS JOIN unnest(follows.theater_ids) AS followed(id)
        WHERE follows.account_id = rule.account_id
        ORDER BY followed.id COLLATE "C"
    ) AS ids
    FROM account_notification_rules rule
    WHERE rule.theater_scope = 'followed'
) f
WHERE r.id = f.id;

ALTER TABLE account_notification_rules
    DROP CONSTRAINT account_notification_rules_theater_scope_check,
    ADD CONSTRAINT account_notification_rules_theater_scope_check
        CHECK (theater_scope IN ('preferred', 'custom', 'none'));

DROP TABLE account_theater_follows;
