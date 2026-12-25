-- Véo publishes two postal codes with a space ("31 770"), which hid the cinemas'
-- department. Synchronization now removes it. Rewrite the stored codes with the
-- hashes of their IGN locations, so both cinemas keep their map position: a
-- matched location is ignored when its hash differs from the cinema's address,
-- and geocoding runs never process a matched location again.
UPDATE theaters AS t
SET postal_code = fix.postal_code
FROM (VALUES ('P6864', '31 770', '31770'), ('G0699', '31 300', '31300'))
    AS fix (provider_id, old_postal_code, postal_code)
WHERE t.provider = 'veo' AND t.provider_id = fix.provider_id AND t.postal_code = fix.old_postal_code;

WITH rehashed AS (
    UPDATE theater_locations AS l
    SET address_hash = fix.address_hash
    FROM (VALUES
        ('P6864', '7d9d3a7b0062697bff17f0ed3a8d4c098f64ce5e82e41484950798c72fe84849', '345eaa6ed985696bb080b8275227be2ce29cdbbd02520aa7e795bd20ab8c1fdf'),
        ('G0699', '17d6e02dd278e687c1cb40a7e58480474b6cd4bb91dd29f18d405dde2389224a', '9d7797ca33e48f260c8b6f5593c4f7bfa342088c5be0bd5c876a3a23074d6b31'))
        AS fix (provider_id, old_address_hash, address_hash)
    WHERE l.provider = 'veo' AND l.provider_theater_id = fix.provider_id AND l.address_hash = fix.old_address_hash
    RETURNING l.provider_theater_id
)
UPDATE theater_location_state SET version = version + 1
WHERE singleton AND EXISTS (SELECT 1 FROM rehashed);
