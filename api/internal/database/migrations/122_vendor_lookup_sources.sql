-- Cinemas missing from MesSeances whose site or ticketing vendor was found on
-- 2026-12-23, starting from the cinemas listed by bobine.art and
-- paris-cine.info: Webedia Movies Pro sites, Cotecine sites and one Cotecine
-- ticketing funnel (Les 400 Coups), and Ciné Digital sites, most of which share
-- the API host of their operator. Each one listed upcoming sessions that day.
-- Addresses come from the cinemas' own sites, else from the CNC list of active
-- cinemas. cnc_id is NULL for Le Rex (Dieppe), which opened after that list. Same
-- keys, website and params as migrations 087, 088, 112 and 113. Rows are inserted
-- disabled; existing rows are left as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('webedia', 'B0024', 'Espace Philippe Noiret (Les Clayes-sous-Bois)', 'https://www.cine-clayes.fr/', '114032', '{}'::jsonb),
    ('webedia', 'P0889', 'La Brèche (Sainte-Foy-la-Grande)', 'https://cinema-pays-foyen.com/', '385793', '{}'::jsonb),
    ('webedia', 'P1015', 'L''Étoile (Mortagne-au-Perche)', 'https://www.cinemaetoile.fr/', '278721', '{}'::jsonb),
    ('webedia', 'P1618', 'Gérard Philipe (Gujan-Mestras)', 'https://www.cinema-gujanmestras.fr/', '188933', '{}'::jsonb),
    ('webedia', 'P7829', 'Cinéma Théâtre (Château-Thierry)', 'https://www.cine-chateau.fr/', '104994', '{}'::jsonb),
    ('webedia', 'P7881', 'Le Palace (Surgères)', 'https://www.lepalace-surgeres.fr/', '370483', '{}'::jsonb),
    ('cotecine', '590', 'Les 400 Coups (Angers)', 'https://400-coups-vad.cotecine.fr/', '18861', '{"address": "12 rue Claveau", "postal_code": "49100", "city": "Angers", "mode": "ticketing"}'::jsonb),
    ('cotecine', '3799', 'Le Rex (Foix)', 'https://www.cineazur.fr/foix/', '162212', '{"address": "2 place du 8 Mai 1945", "postal_code": "09000", "city": "Foix"}'::jsonb),
    ('cotecine', '4167', 'Le Vertigo (Graulhet)', 'https://www.cineazur.fr/graulhet/', '184252', '{"address": "15 rue de la Mégisserie", "postal_code": "81300", "city": "Graulhet"}'::jsonb),
    ('cotecine', '4404', 'Le Rex (Saint-Léonard-de-Noblat)', 'https://www.cinemasaintleonard.fr/', '398251', '{"address": "7 boulevard Henri Barbusse", "postal_code": "87400", "city": "Saint-Léonard-de-Noblat"}'::jsonb),
    ('cinedigital', 'bastialeregent', 'Le Régent (Bastia)', 'https://bastialeregent.cine.boutique/', '41142', '{"name": "Le Régent", "address": "5 ter rue César Campinchi", "postal_code": "20200", "city": "Bastia"}'::jsonb),
    ('cinedigital', 'camaretlerocamadour', 'Le Rocamadour (Camaret-sur-Mer)', 'https://camaretlerocamadour.cine.boutique/', '82762', '{"name": "Le Rocamadour", "address": "4 bis rue du Roz", "postal_code": "29570", "city": "Camaret-sur-Mer"}'::jsonb),
    ('cinedigital', 'chateaubriantatlantic', 'Émeraude Cinémas (Châteaubriant)', 'https://chateaubriantatlantic.cine.boutique/', '104051', '{"name": "Émeraude Cinémas", "address": "21 rue de la Vernisserie", "postal_code": "44110", "city": "Châteaubriant"}'::jsonb),
    ('cinedigital', 'cinemacharmoille', 'Cinéma de Charmoille (Charmoille)', 'https://cinemacharmoille.cine.boutique/', '102531', '{"name": "Cinéma de Charmoille", "address": "1 rue du Conot", "postal_code": "25380", "city": "Charmoille"}'::jsonb),
    ('cinedigital', 'dieppelerex', 'DSN Le Rex (Dieppe)', 'https://dieppelerex.cine.boutique/', NULL, '{"name": "DSN Le Rex", "address": "Place Nationale", "postal_code": "76200", "city": "Dieppe"}'::jsonb),
    ('cinedigital', 'diepperenoir', 'DSN Jean Renoir (Dieppe)', 'https://diepperenoir.cine.boutique/', '138345', '{"name": "DSN Jean Renoir", "address": "1 quai Bérigny", "postal_code": "76200", "city": "Dieppe"}'::jsonb),
    ('cinedigital', 'dinanverslelarge', 'Émeraude Cinémas (Dinan)', 'https://dinanverslelarge.cine.boutique/', '138901', '{"name": "Émeraude Cinémas", "address": "4 route de Dinard", "postal_code": "22100", "city": "Dinan"}'::jsonb),
    ('cinedigital', 'dinardles2alizes', 'Les 2 Alizés (Dinard)', 'https://dinardles2alizes.cine.boutique/', '138922', '{"name": "Les 2 Alizés", "address": "2 boulevard Albert 1er", "postal_code": "35800", "city": "Dinard"}'::jsonb),
    ('cinedigital', 'gardanne3casino', '3 Casino (Gardanne)', 'https://gardanne3casino.cine.boutique/', '172961', '{"name": "3 Casino", "address": "11 cours Forbin", "postal_code": "13120", "city": "Gardanne"}'::jsonb),
    ('cinedigital', 'guillestrelerioubel', 'Le Rioubel (Guillestre)', 'https://guillestrelerioubel.cine.boutique/', '188341', '{"name": "Le Rioubel", "address": "Quartier La Longeagne", "postal_code": "05600", "city": "Guillestre"}'::jsonb),
    ('cinedigital', 'larichardaisemeraude', 'Émeraude Cinémas (La Richardais)', 'https://larichardaisemeraude.cine.boutique/', '724080', '{"name": "Émeraude Cinémas", "address": "3 rue des Villes Billy", "postal_code": "35780", "city": "La Richardais"}'::jsonb),
    ('cinedigital', 'leognancentreculturel', 'Espace culturel Georges Brassens (Léognan)', 'https://leognancentreculturel.cine.boutique/', '222821', '{"name": "Espace culturel Georges Brassens", "address": "13 rue du 19 Mars 1962", "postal_code": "33850", "city": "Léognan"}'::jsonb),
    ('cinedigital', 'voironlemail', 'PASS''R''L Le Mail (Voiron)', 'https://voironlemail.cine.boutique/', '464706', '{"name": "PASS''R''L Le Mail", "address": "Rue des Fabriques", "postal_code": "38500", "city": "Voiron"}'::jsonb),
    ('cinedigital', 'voironlesecrans', 'PASS''R''L Les Écrans (Voiron)', 'https://voironlesecrans.cine.boutique/', '464692', '{"name": "PASS''R''L Les Écrans", "address": "Rue Georges Clemenceau", "postal_code": "38500", "city": "Voiron"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
