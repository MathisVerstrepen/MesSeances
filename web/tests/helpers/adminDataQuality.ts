import type {
  AdminDataQualityAlert,
  AdminDataQualityResponse,
} from '../../app/types/api.ts'

function alert(
  id: string,
  check: string,
  changes: Partial<AdminDataQualityAlert> = {},
): AdminDataQualityAlert {
  return {
    id,
    check,
    theater_id: `scare-${id}`,
    name: `Cinéma ${id}`,
    city: 'Foix',
    provider: 'scare',
    published: true,
    message: 'Aucune séance sur 7 jours',
    since: '2026-12-22T13:00:00Z',
    ...changes,
  }
}

/** What the API answers: every check, six alerts and two dismissals. */
export function dataQuality(
  changes: Partial<AdminDataQualityResponse> = {},
): AdminDataQualityResponse {
  return {
    evaluated_at: '2026-12-24T12:02:00Z',
    undetermined: 0,
    checks: [
      { key: 'emptying', title: 'Cinéma qui se vide', severity: 'important' },
      {
        key: 'few_showtimes',
        title: 'Presque aucune séance',
        severity: 'to_check',
      },
      {
        key: 'double_booked_room',
        title: 'Deux films dans la même salle à la même heure',
        severity: 'to_check',
      },
      {
        key: 'night_showtimes',
        title: 'Séance entre 1 h 30 et 8 h',
        severity: 'to_check',
      },
      {
        key: 'no_booking_link',
        title: 'Aucun lien de réservation',
        severity: 'info',
      },
    ],
    alerts: [
      alert('1', 'emptying', {
        theater_id: 'cotecine-4019',
        provider: 'cotecine',
        name: 'Café des Images',
        city: 'Hérouville-Saint-Clair',
        message: '1 séance sur 7 jours, contre 69 par semaine d’habitude',
      }),
      alert('2', 'emptying', {
        theater_id: 'pathe-cinema-le-cezanne',
        provider: 'pathe',
        name: 'Le Cézanne',
        city: 'Aix-en-Provence',
        published: false,
        message: 'Absent de sa source',
      }),
      alert('3', 'few_showtimes'),
      alert('4', 'few_showtimes', { message: '2 séances sur 7 jours' }),
      alert('5', 'double_booked_room', {
        theater_id: 'grandecran-W3356',
        provider: 'grandecran',
        name: 'Sainte-Eulalie',
        city: 'Sainte-Eulalie',
        message:
          'Salle Premium CINEMAX® le 4 janvier à 13:30 : Dune : Troisième partie et Hunger Games : Lever de soleil sur la moisson, et 5 autres cas',
      }),
      alert('6', 'no_booking_link', {
        message: '303 séances sur 14 jours, sans lien de réservation',
      }),
    ],
    dismissed: [
      {
        ...alert('7', 'few_showtimes', { name: 'Le Molière' }),
        closed: false,
        reason: 'Fermé pour travaux',
        until: '2027-02-02',
        dismissed_at: '2026-12-23T09:00:00Z',
      },
      {
        ...alert('8', 'no_booking_link', { name: 'Utopia Bordeaux' }),
        closed: true,
        reason: 'Pas de vente en ligne',
        until: null,
        dismissed_at: '2026-12-20T09:00:00Z',
      },
    ],
    ...changes,
  }
}
