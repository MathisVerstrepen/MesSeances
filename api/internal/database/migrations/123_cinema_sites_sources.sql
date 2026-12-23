-- Cinemas read on their own website, outside any platform shared by several
-- cinemas. The generic provider is registered here with two of them. Each source
-- key names the reader of the site in the application; cnc_id is the CNC
-- establishment number; params holds the cinema name and address (name, address,
-- postal_code, city). Rows are inserted disabled.

INSERT INTO providers (key) VALUES ('cinemasites');

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('cinemasites', 'cosmograph', 'American Cosmograph (Toulouse)', 'https://www.american-cosmograph.fr/', '430243', '{"name": "American Cosmograph", "address": "24 rue Montardy", "postal_code": "31000", "city": "Toulouse"}'::jsonb),
    ('cinemasites', 'lepalace-martigues', 'Le Palace (Martigues)', 'https://www.cinema-lepalace.com/', '720250', '{"name": "Le Palace", "address": "Avenue Auguste Baron, ZAC des Plaines de Figuerolles", "postal_code": "13500", "city": "Martigues"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
