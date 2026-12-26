import type { AdminSyncConnectorFailure, Provider } from '../types/api.ts'
import { SCHEDULE_FAILURE_LABELS } from './adminSyncScheduleRuns.ts'
import type {
  AdminSyncSourceConnector,
  AdminSyncSourceRow,
} from './adminSyncSources.ts'

/** From this many cinemas, a change is confirmed by typing their number. */
export const TYPED_CONFIRMATION_COUNT = 20

export interface AdminSyncSourceImpact {
  count: number
  enabled: number
  upcoming: number
  silent: number
  /** Never enabled yet: the selection is an activation of new cinemas. */
  allDisabled: boolean
  connectors: {
    provider: Provider
    label: string
    count: number
    /** No cinema of this connector would stay enabled. */
    emptied: boolean
    lastRunAt: string | null
    medianSeconds: number | null
  }[]
}

export function adminSyncSourceImpact(
  selected: readonly AdminSyncSourceRow[],
  connectors: readonly AdminSyncSourceConnector[],
): AdminSyncSourceImpact {
  const enabled = selected.filter((row) => row.enabled)
  return {
    count: selected.length,
    enabled: enabled.length,
    upcoming: selected.reduce((total, row) => total + row.upcoming, 0),
    silent: selected.filter((row) => row.state === 'silent').length,
    allDisabled: enabled.length === 0,
    connectors: connectors.flatMap((connector) => {
      const own = (row: AdminSyncSourceRow) =>
        row.provider === connector.provider
      const count = selected.filter(own).length
      if (!count) return []
      return [
        {
          provider: connector.provider,
          label: connector.label,
          count,
          emptied:
            connector.enabled > 0 &&
            enabled.filter(own).length === connector.enabled,
          lastRunAt: connector.lastRunAt,
          medianSeconds: connector.medianSeconds,
        },
      ]
    }),
  }
}

export function needsTypedCount(count: number): boolean {
  return count >= TYPED_CONFIRMATION_COUNT
}

/** Accepts the number as the page writes it, with a space for thousands. */
export function isTypedCount(typed: string, count: number): boolean {
  return typed.replace(/\s/g, '') === String(count)
}

/** `≈ 4 min`; a connector that never ran has no duration to expect. */
export function expectedSyncDuration(connector: {
  lastRunAt: string | null
  medianSeconds: number | null
}): string {
  if (connector.lastRunAt === null) return 'première fois'
  if (connector.medianSeconds === null) return '—'
  return `≈ ${Math.max(1, Math.round(connector.medianSeconds / 60))} min`
}

const FAILURE_PLACES = new Map(
  Object.entries({
    client: 'à la connexion',
    sitemap: 'sur le plan du site',
    cinemas: 'sur la liste des cinémas',
    cinema: 'sur la fiche du cinéma',
    program: 'sur le programme',
    showings: 'sur les séances',
    movies: 'sur les films',
  }),
)

const FAILURE_CAUSES = new Map(
  Object.entries({
    transport: 'Connexion impossible',
    transport_unavailable: 'Aucun proxy disponible',
    redirect: 'Redirection inattendue',
    response_read: 'Réponse interrompue',
    response_too_large: 'Réponse trop grande',
    challenge: 'Accès bloqué',
    content_type: 'Format de réponse inattendu',
    invalid_payload: 'Réponse illisible',
    empty_response: 'Réponse vide',
    validation: 'Données refusées',
  }),
)

/** `HTTP 404 sur la liste des cinémas`. */
export function describeConnectorFailure(
  failure: AdminSyncConnectorFailure,
): string {
  const cause =
    failure.category === 'http_status' && failure.http_status
      ? `HTTP ${failure.http_status}`
      : FAILURE_CAUSES.get(failure.category ?? '')
  if (!cause) return SCHEDULE_FAILURE_LABELS[failure.error_code]
  const place = FAILURE_PLACES.get(failure.operation ?? '')
  return place ? `${cause} ${place}` : cause
}
