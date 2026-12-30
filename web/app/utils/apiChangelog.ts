/**
 * What changed for users of the public API, newest first. Add an entry with
 * every visible change to a public route; a change that breaks clients is
 * announced here at least 30 days before it ships. Code goes between backticks.
 */
export const apiChangelog = [
  {
    date: '2026-12-30',
    changes: [
      '`tmdb_id` ajouté au film de chaque séance et du programme d’une ville.',
      '`accepted_passes` est toujours une liste dans `/timeline`, vide si aucune carte n’est connue.',
      'Chaque champ des réponses est décrit dans la référence et la spécification.',
    ],
  },
  {
    date: '2026-12-29',
    changes: [
      'Salles Premium : valeur `premium_room` dans `labels`, et champ `premium` sur les cinémas.',
    ],
  },
  {
    date: '2026-12-26',
    changes: [
      'Recherche autour d’un point avec `near` et `radius_km`.',
      'Films retrouvés par identifiant TMDB : `tmdb_id` dans le catalogue, ou `tmdb-film-1003596` à la place du slug.',
      'Nouvelle route `/movies/{slug}` pour la fiche d’un film.',
      'Séances d’un film sans `date` : aujourd’hui, ou le prochain jour de séance.',
      'Un cinéma absent du catalogue est ignoré et signalé dans `unknown_theaters`.',
      'Un paramètre inconnu renvoie désormais une erreur `400`.',
    ],
  },
  {
    date: '2026-12-22',
    changes: [
      'Nouvelle route `/cities/{slug}/programme` : une ville, film par film.',
      'Avant-premières, débats, ciné-clubs et classiques signalés sur chaque séance.',
    ],
  },
] as const satisfies readonly { date: string; changes: readonly string[] }[]
