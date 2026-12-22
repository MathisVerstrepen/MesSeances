-- Ciné Digital (Cine Office): independent cinemas whose "<cinema>.cine.boutique"
-- ticketing site opens the API of "<cinema>.cineoffice.fr". The generic provider
-- is registered here with four cinemas of Paris and its inner suburbs. Each
-- source key is the host name shared by both sites; website is the ticketing
-- site; cnc_id is the CNC establishment number, unknown for a cinema missing
-- from the CNC list; params holds the cinema name and address (name, address,
-- postal_code, city), which the connector does not read from the API. Rows are
-- inserted disabled.

INSERT INTO providers (key) VALUES ('cinedigital');

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('cinedigital', 'fontenaysousboiskosmos', 'Le Kosmos (Fontenay-sous-Bois)', 'https://fontenaysousboiskosmos.cine.boutique/', '164112', '{"name": "Le Kosmos", "address": "243 ter avenue de la République", "postal_code": "94120", "city": "Fontenay-sous-Bois"}'::jsonb),
    ('cinedigital', 'joinvillelepontprevert', 'Cinéma Prévert (Joinville-le-Pont)', 'https://joinvillelepontprevert.cine.boutique/', '204534', '{"name": "Cinéma Prévert", "address": "23 rue de Paris", "postal_code": "94340", "city": "Joinville-le-Pont"}'::jsonb),
    ('cinedigital', 'maisonsalforttheatre', 'Théâtre Claude Debussy (Maisons-Alfort)', 'https://maisonsalforttheatre.cine.boutique/', '241923', '{"name": "Théâtre Claude Debussy", "address": "116 avenue du Général de Gaulle", "postal_code": "94700", "city": "Maisons-Alfort"}'::jsonb),
    ('cinedigital', 'parisleciney', 'Le CiNey (Paris)', 'https://parisleciney.cine.boutique/', NULL, '{"name": "Le CiNey", "address": "126 boulevard Ney", "postal_code": "75018", "city": "Paris"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
