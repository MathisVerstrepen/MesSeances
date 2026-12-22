-- Eight Paris cinemas that publish no programme page and sell through a
-- Cotecine ticketing funnel. "website" is the funnel base URL and the
-- "ticketing" mode of "params" makes the connector read it. The Grand Rex
-- funnel also sells its tours and its escape game all year round:
-- "excluded_films" leaves out Rex Studios, Sauvez le cinéma ! and the guided
-- tour. Rows are inserted disabled; existing rows are left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('cotecine', '577', 'Le Grand Rex (Paris)', 'https://legrandrex.cotecine.fr/', '311', '{"address": "1 boulevard Poissonnière", "postal_code": "75002", "city": "Paris", "mode": "ticketing", "excluded_films": ["529536", "608494", "117574"]}'::jsonb),
    ('cotecine', '841', 'Lucernaire (Paris)', 'https://lucernaire-vad.cotecine.fr/', '814', '{"address": "53 rue Notre-Dame-des-Champs", "postal_code": "75006", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '1854', 'Christine Cinéma Club (Paris)', 'https://christinecinemaclub.cotecine.fr/', '883', '{"address": "4 rue Christine", "postal_code": "75006", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3664', 'Écoles Cinéma Club (Paris)', 'https://ecolescinemaclub.cotecine.fr/', '8374', '{"address": "23 rue des Écoles", "postal_code": "75005", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3727', 'Studio 28 (Paris)', 'https://www.monticketstudio28.cotecine.fr/', '3741', '{"address": "10 rue Tholozé", "postal_code": "75018", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3729', 'Club de l''Étoile (Paris)', 'https://clubdeletoile-vad.cotecine.fr/', '9802', '{"address": "14 rue Troyon", "postal_code": "75017", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3881', 'Filmothèque du Quartier Latin (Paris)', 'https://lafilmotheque-vad.cotecine.fr/', '8425', '{"address": "9 rue Champollion", "postal_code": "75005", "city": "Paris", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3961', 'Espace Saint-Michel (Paris)', 'https://achat.espacesaintmichel.com/', '8361', '{"address": "7 place Saint-Michel", "postal_code": "75005", "city": "Paris", "mode": "ticketing"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
