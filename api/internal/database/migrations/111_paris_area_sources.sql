-- Fifteen cinemas of Paris and its inner suburbs that MesSeances lacked and
-- that existing connectors already serve: twelve Webedia Movies Pro cinemas
-- (the three Multiciné cinemas share one site), two members of the SCARE open
-- programme and one Cinegroup site. Keys, website, cnc_id and params follow
-- migrations 086 to 088. Rows are inserted disabled; existing rows are left
-- as is.

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id)
VALUES
    ('webedia', 'B0014', 'Les Lumières (Nanterre)', 'https://www.leslumieres-nanterre.fr/', '284490'),
    ('webedia', 'B0082', 'L''Hélios (Colombes)', 'https://www.helios-cinema.fr/', '117051'),
    ('webedia', 'B0094', 'Les 3 Pierrots (Saint-Cloud)', 'https://cinema3pierrots.fr/', '379671'),
    ('webedia', 'B0203', 'Le Capitole (Suresnes)', 'https://cinema-lecapitole.com/', '370411'),
    ('webedia', 'C0012', 'Les 5 Caumartin (Paris)', 'https://www.multicine.fr/', '2982'),
    ('webedia', 'C0025', 'Les 7 Parnassiens (Paris)', 'https://www.multicine.fr/', '821'),
    ('webedia', 'C0041', 'Nouvel Odéon (Paris)', 'https://www.nouvelodeon.com/', '8341'),
    ('webedia', 'C0076', 'Cinéma du Panthéon (Paris)', 'https://www.cinemadupantheon.fr/', '8391'),
    ('webedia', 'C0089', 'Max Linder Panorama (Paris)', 'https://www.maxlinder.com/', '301'),
    ('webedia', 'C0096', 'Le Saint Germain des Prés (Paris)', 'https://www.lesaintgermaindespres.com/', '9252'),
    ('webedia', 'C0108', 'Élysées Lincoln (Paris)', 'https://www.multicine.fr/', '55'),
    ('webedia', 'C6336', 'Publicis Cinémas (Paris)', 'https://www.publiciscinemas.com/', '1031'),
    ('scare', '2059034', 'Alice Guy (Bobigny)', NULL, '59034'),
    ('scare', '2314413', 'Maison des Arts - Gérard Philipe (Le Plessis-Robinson)', 'https://maisondesarts.plessis-robinson.com/', '314413')
ON CONFLICT (provider, source_key) DO NOTHING;

INSERT INTO sync_sources (provider, source_key, name, website, cnc_id, params)
VALUES
    ('cotecine', '4630', 'Jeu de Paume (Paris)', 'https://www.cinema.jeudepaume.org/', '9008', '{"address": "1 place de la Concorde", "postal_code": "75008", "city": "Paris"}'::jsonb)
ON CONFLICT (provider, source_key) DO NOTHING;
