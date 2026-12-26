-- A saved manual position lost everything that explained it. Keep the hash of
-- the address it was chosen for, where the point came from and when a person
-- last confirmed it. Existing manual rows keep null everywhere: their positions
-- stay valid and published, and an unknown hash is never read as a changed
-- address.

ALTER TABLE theater_locations
    ADD COLUMN manual_origin varchar(16),
    ADD COLUMN verified_at timestamptz,
    DROP CONSTRAINT theater_locations_check3,
    ADD CONSTRAINT theater_locations_address_hash_check
        CHECK ((source = 'ign' AND address_hash ~ '^[a-f0-9]{64}$') OR
               (source = 'manual' AND (address_hash IS NULL OR address_hash ~ '^[a-f0-9]{64}$'))),
    ADD CONSTRAINT theater_locations_manual_origin_check
        CHECK (manual_origin IS NULL OR (source = 'manual' AND manual_origin IN ('ign', 'point'))),
    ADD CONSTRAINT theater_locations_verified_at_check
        CHECK (verified_at IS NULL OR latitude IS NOT NULL);
