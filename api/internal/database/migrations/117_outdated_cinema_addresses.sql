-- Two seeded cinemas carry an address that is not theirs any more, found on
-- 2026-12-22 while reviewing cinema locations. The Villedieu-les-Poêles cinema
-- left place du Presbytère for a new building at 14 rue des Costils (company
-- register, tourist office) and is known there as Villedieu Cinéma. The Cotignac
-- cinema gives 8 rue Saint-Joseph on its own site. Source keys do not change, so
-- cinema pages, history and manual locations are kept. The next sync of each
-- source publishes the new values.

UPDATE sync_sources
SET name = 'Villedieu Cinéma (Villedieu-les-Poêles-Rouffigny)',
    params = params || '{"name": "Villedieu Cinéma", "address": "14 rue des Costils"}'::jsonb,
    updated_at = now()
WHERE provider = 'cinedigital' AND source_key = 'villedieucinema';

UPDATE sync_sources
SET params = params || '{"address": "8 rue Saint-Joseph"}'::jsonb,
    updated_at = now()
WHERE provider = 'cotecine' AND source_key = '3999';
