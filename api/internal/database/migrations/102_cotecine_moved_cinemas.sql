-- Five cinemas seeded by migration 088 left Cotecine for another vendor, so
-- their Cinegroup programme page now redirects or returns 404 and fails every
-- Cotecine synchronization. L'Archipel, La Bobine, L'Ellipse and Laetitia
-- moved to Webedia Movies Pro sites (keyed by Boxoffice theater id, website is
-- the site origin); L'Étoile (Carantec) moved to TicketingCiné site EMS1103,
-- which migration 097 left out because Cotecine already covered it. Each
-- cinema is re-seeded under its new provider with the CNC establishment number
-- and enabled state of its Cotecine row, which is then deleted. A cinema with
-- no Cotecine row left is inserted disabled; existing rows are left as is.

WITH moved (provider, source_key, name, website, cnc_id, cotecine_key) AS (
    VALUES
        ('webedia', 'C0134', 'L''Archipel (Paris)', 'https://www.larchipel.net/', '1392', '1731'),
        ('webedia', 'P6865', 'La Bobine (Bréal-sous-Montfort)', 'https://www.cinelabobine35.fr/', '71942', '563'),
        ('webedia', 'W2000', 'L''Ellipse (Ajaccio)', 'https://www.cinema-ajaccio.fr/', '13686', '4462'),
        ('webedia', 'P0927', 'Laetitia (Ajaccio)', 'https://www.cinema-ajaccio.fr/', '13693', '4464'),
        ('ticketingcine', 'EMS1103', 'L''Étoile (Carantec)', 'https://www.cinema-etoile-carantec.com/', '85902', '4173')
), inserted AS (
    INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, enabled)
    SELECT moved.provider, moved.source_key, moved.name, moved.website, moved.cnc_id, coalesce(cotecine.enabled, false)
    FROM moved
    LEFT JOIN sync_sources cotecine ON cotecine.provider = 'cotecine' AND cotecine.source_key = moved.cotecine_key
    ON CONFLICT (provider, source_key) DO NOTHING
)
DELETE FROM sync_sources
USING moved
WHERE sync_sources.provider = 'cotecine' AND sync_sources.source_key = moved.cotecine_key;
