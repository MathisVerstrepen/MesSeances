-- Cineville Lorient (cineville 693) sits in Vannes on the site: the source gives
-- it Vannes' postal code, IGN only found a Vannes square for it, and that
-- suggestion was saved by hand. A manual location is never geocoded again and
-- the admin cannot edit it, so it is corrected here with the IGN position of
-- boulevard Maréchal Joffre in Lorient. The connector now publishes 56100.
-- Only the known wrong position is replaced.

WITH corrected AS (
    UPDATE theater_locations
    SET latitude = 47.751655, longitude = -3.364763, updated_at = now()
    WHERE provider = 'cineville' AND provider_theater_id = '693'
      AND status = 'manual' AND latitude = 47.654268 AND longitude = -2.757404
    RETURNING provider_theater_id
)
UPDATE theater_location_state SET version = version + 1
WHERE singleton AND EXISTS (SELECT 1 FROM corrected);
