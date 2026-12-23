-- Notre-Billetterie (Forum Sirius): theatres and cultural centres whose
-- "<key>.notre-billetterie.fr" ticketing site also sells the sessions of their
-- cinema. The generic provider is registered here with six cinemas. Each source
-- key is the host name of the ticketing site, which website repeats; cnc_id is
-- the CNC establishment number; params holds the cinema name and address (name,
-- address, postal_code, city), the code of the calendar holding the films
-- (calendar, where {season} stands for the current season, 2627), the only hall
-- to read when others host conferences (hall) and the site that completes the
-- films (film_pages). Rows are inserted disabled.

INSERT INTO providers (key) VALUES ('notrebilletterie');

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('notrebilletterie', 'cda95', 'Centre des Arts (Enghien-les-Bains)', 'https://cda95.notre-billetterie.fr/', '147084', '{"name": "Centre des Arts", "address": "12-16 rue de la Libération", "postal_code": "95880", "city": "Enghien-les-Bains", "calendar": "CINE{season}"}'::jsonb),
    ('notrebilletterie', 'jouylemoutier', 'Centre culturel (Jouy-le-Moutier)', 'https://jouylemoutier.notre-billetterie.fr/', '205601', '{"name": "Centre culturel", "address": "96 avenue des Bruzacques", "postal_code": "95280", "city": "Jouy-le-Moutier", "calendar": "CINE"}'::jsonb),
    ('notrebilletterie', 'larose', 'Le Méliès (Villeneuve-d''Ascq)', 'https://larose.notre-billetterie.fr/', '457563', '{"name": "Le Méliès", "address": "11 rue Traversière", "postal_code": "59650", "city": "Villeneuve-d''Ascq", "calendar": "CINE{season}", "film_pages": "larose"}'::jsonb),
    ('notrebilletterie', 'merysuroise', 'La Luciole (Méry-sur-Oise)', 'https://merysuroise.notre-billetterie.fr/', '258952', '{"name": "La Luciole", "address": "1 route de Pontoise", "postal_code": "95540", "city": "Méry-sur-Oise", "calendar": "CINE", "hall": "LUCIN"}'::jsonb),
    ('notrebilletterie', 'theatredugardechasse', 'Théâtre du Garde-Chasse (Les Lilas)', 'https://theatredugardechasse.notre-billetterie.fr/', '226883', '{"name": "Théâtre du Garde-Chasse", "address": "2 avenue Waldeck Rousseau", "postal_code": "93260", "city": "Les Lilas", "calendar": "CINE"}'::jsonb),
    ('notrebilletterie', 'ville-barentin', 'Théâtre Montdory (Barentin)', 'https://ville-barentin.notre-billetterie.fr/', '39174', '{"name": "Théâtre Montdory", "address": "Rue du Général Giraud", "postal_code": "76360", "city": "Barentin", "calendar": "CINE"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
