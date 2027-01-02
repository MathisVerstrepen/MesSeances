import type {
  AdminDataQualityAlert,
  AdminDataQualityCheck,
  AdminDataQualityResponse,
  AdminDataQualitySeverity,
} from '../types/api.ts'
import type { AdminLink } from './adminTools.ts'

export type AdminDataQualityView =
  | 'toutes'
  | 'importantes'
  | 'a-verifier'
  | 'information'
  | 'ecartees'

/** The views of the page, named in its address by `etat`. */
export const adminDataQualityViews = [
  { value: 'toutes', label: 'Toutes', severity: null },
  { value: 'importantes', label: 'Importantes', severity: 'important' },
  { value: 'a-verifier', label: 'À vérifier', severity: 'to_check' },
  { value: 'information', label: 'Information', severity: 'info' },
  { value: 'ecartees', label: 'Écartées', severity: null },
] as const satisfies readonly {
  value: AdminDataQualityView
  label: string
  severity: AdminDataQualitySeverity | null
}[]

export const adminDataQualitySeverityLabels = {
  important: 'Important',
  to_check: 'À vérifier',
  info: 'Information',
} satisfies Record<AdminDataQualitySeverity, string>

/** The view asked by the address; every open alert by default. */
export function adminDataQualityView(
  value: string | null | undefined | (string | null)[],
): AdminDataQualityView {
  return (
    adminDataQualityViews.find((view) => view.value === value)?.value ??
    'toutes'
  )
}

export interface AdminDataQualityGroup {
  check: AdminDataQualityCheck
  alerts: AdminDataQualityAlert[]
}

/** The open alerts of a view by check, without the checks that found nothing. */
export function groupAdminDataQualityAlerts(
  { checks, alerts }: AdminDataQualityResponse,
  view: AdminDataQualityView,
): AdminDataQualityGroup[] {
  if (view === 'ecartees') return []
  const severity = adminDataQualityViews.find(
    ({ value }) => value === view,
  )?.severity
  return checks
    .filter((check) => !severity || check.severity === severity)
    .map((check) => ({
      check,
      alerts: alerts.filter((alert) => alert.check === check.key),
    }))
    .filter((group) => group.alerts.length > 0)
}

/** What each view holds. */
export function countAdminDataQuality(
  response: AdminDataQualityResponse,
  view: AdminDataQualityView,
): number {
  return view === 'ecartees'
    ? response.dismissed.length
    : groupAdminDataQualityAlerts(response, view).reduce(
        (total, { alerts }) => total + alerts.length,
        0,
      )
}

/**
 * Where its source is managed. A cinema its source dropped is no longer in the
 * list of the chains: the page of the sync names what is missing.
 */
export function adminDataQualitySourceLink(
  alert: Pick<AdminDataQualityAlert, 'theater_id' | 'provider' | 'published'>,
): AdminLink {
  return alert.published
    ? { path: '/admin/sync-sources', query: { cinema: alert.theater_id } }
    : { path: '/admin/sync', query: { source: alert.provider } }
}
