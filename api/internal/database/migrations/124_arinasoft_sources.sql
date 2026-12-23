-- ArinaSoft: cinemas whose ticketing site is made by ArinaSoft, on
-- "<name>.webticket.fr" or on a domain of their own. The generic provider is
-- registered here with six cinemas. source_key is a short name for the cinema;
-- website is the root of the site; cnc_id is the CNC establishment number;
-- params holds the cinema name and address (name, address, postal_code, city),
-- from the sites and the CNC list of cinemas. Rows are inserted disabled.

INSERT INTO providers (key) VALUES ('arinasoft');

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('arinasoft', 'bordsdemarne', 'Centre des Bords de Marne (Le Perreux-sur-Marne)', 'https://billetterie.cine.cdbm.org/', '307692', '{"name": "Centre des Bords de Marne", "address": "2 rue de la Prairie", "postal_code": "94170", "city": "Le Perreux-sur-Marne"}'::jsonb),
    ('arinasoft', 'concordemitry', 'Le Concorde (Mitry-Mory)', 'https://concordemitry.webticket.fr/', '263912', '{"name": "Le Concorde", "address": "4 avenue des Bosquets", "postal_code": "77290", "city": "Mitry-Mory"}'::jsonb),
    ('arinasoft', 'florida', 'Florida (Saint-Savinien)', 'https://cinemaflorida.fr/', '416021', '{"name": "Florida", "address": "65 quai des Fleurs", "postal_code": "17350", "city": "Saint-Savinien"}'::jsonb),
    ('arinasoft', 'gencay', 'Cinéma de Gençay (Gençay)', 'https://cinemadegencay.fr/', '174961', '{"name": "Cinéma de Gençay", "address": "Passage des 3 Marchands", "postal_code": "86160", "city": "Gençay"}'::jsonb),
    ('arinasoft', 'sezart', 'Le Sez''Art (Sézanne)', 'https://le-sezart.webticket.fr/', '362773', '{"name": "Le Sez''Art", "address": "Rue des Lys", "postal_code": "51120", "city": "Sézanne"}'::jsonb),
    ('arinasoft', 'yvesmontand', 'Yves Montand (Livry-Gargan)', 'https://ccyvesmontand.webticket.fr/', '229833', '{"name": "Yves Montand", "address": "36 rue Eugène Massé", "postal_code": "93190", "city": "Livry-Gargan"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
