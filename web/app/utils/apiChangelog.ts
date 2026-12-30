/**
 * What changed for users of the public API, newest first. Add an entry with
 * every visible change to a public route. Code goes between backticks.
 */
export const apiChangelog = [
  {
    date: '2026-12-30',
    changes: [
      '`city` accepté par `/movies` : les films à l’affiche d’une ville.',
      '`tmdb_id` ajouté au film de chaque séance et du programme d’une ville.',
      '`accepted_passes` est toujours une liste dans `/timeline`, vide si aucune carte n’est connue.',
      '`french_release_date` ajouté au programme d’une ville.',
      '`booking_url` vaut toujours `null`, et non un texte vide, quand le cinéma ne donne pas de lien.',
      '`ETag` et réponse `304` aussi sur les séances d’un cinéma.',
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

/**
 * Changes that break clients, announced at least 30 days before they ship.
 * `date` is the earliest day they may go live: push it back if the release that
 * publishes the announcement is late. Move an entry to `apiChangelog` once live.
 */
export const apiAnnouncedChanges = [
  {
    date: '2027-02-15',
    changes: [
      '`city=lille` ne renverra plus que les cinémas de Lille. Pour garder ceux de Villeneuve-d’Ascq, faites un second appel avec `city=villeneuve-d-ascq`.',
      'Une valeur inconnue dans `city`, `chain`, `genres` ou le `sort` de `/movies` renverra une erreur `400`. Aujourd’hui, elle donne une réponse vide ou est ignorée.',
    ],
  },
] as const satisfies readonly { date: string; changes: readonly string[] }[]
