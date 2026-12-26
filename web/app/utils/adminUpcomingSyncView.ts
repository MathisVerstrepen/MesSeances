import type { UpcomingSyncIssue } from '../composables/useAdminUpcomingSync.ts'
import type { AdminUpcomingSyncResponse } from '../types/api.ts'
import { momentPhrase, shortMoment } from './adminUpcomingView.ts'

export interface UpcomingSyncState {
  job: AdminUpcomingSyncResponse['job']
  issue: UpcomingSyncIssue | null
  pending: 'status' | 'start' | null
  paused: boolean
  /** Last success known by the list; null when it was never synchronized. */
  lastSuccess: string | null
  now: Date
}

export interface UpcomingSyncView {
  tone: 'neutral' | 'running' | 'warning' | 'error'
  icon: 'idle' | 'running' | 'done' | 'alert'
  /** On the closed menu. */
  label: string
  title: string
  lines: string[]
  /** What the button does; null when nothing can be done here. */
  action: 'start' | 'check' | 'resume' | null
  actionLabel: string
}

const issues = {
  failed: { label: 'TMDB en échec', title: 'Échec', action: 'start' },
  busy: {
    label: 'TMDB occupé',
    title: 'Une tâche TMDB est déjà en cours',
    action: 'start',
  },
  not_started: {
    label: 'TMDB · à vérifier',
    title: 'Démarrage impossible',
    action: 'check',
  },
  unconfirmed: {
    label: 'TMDB · à vérifier',
    title: 'Démarrage non confirmé',
    action: 'check',
  },
  unknown: {
    label: 'TMDB · à vérifier',
    title: 'Statut inconnu',
    action: 'check',
  },
  unavailable: {
    label: 'TMDB indisponible',
    title: 'Service indisponible',
    action: 'check',
  },
  expired: {
    label: 'TMDB · session expirée',
    title: 'Session expirée',
    action: null,
  },
} satisfies Record<
  UpcomingSyncIssue,
  Pick<UpcomingSyncView, 'label' | 'title' | 'action'>
>

const actionLabels = {
  start: 'Synchroniser',
  check: 'Vérifier le statut',
  resume: 'Reprendre le suivi',
}

function lastSuccess({ job, lastSuccess: listed }: UpcomingSyncState) {
  const finished = job?.state === 'succeeded' ? job.finished_at : null
  if (!finished || !listed) return finished ?? listed
  return Date.parse(finished) > Date.parse(listed) ? finished : listed
}

function describe(
  state: UpcomingSyncState,
): Omit<UpcomingSyncView, 'actionLabel'> {
  const { job, issue, pending, paused, now } = state
  const success = lastSuccess(state)
  const successLine = success
    ? [`Dernière réussite : ${shortMoment(success, now)}`]
    : []
  if (issue)
    return {
      ...issues[issue],
      title:
        issue === 'failed' && job?.finished_at
          ? `Échec ${momentPhrase(job.finished_at, now)}`
          : issues[issue].title,
      tone: issue === 'busy' ? 'warning' : 'error',
      icon: 'alert',
      lines: successLine,
    }
  if (pending === 'start')
    return {
      tone: 'running',
      icon: 'running',
      label: 'TMDB · démarrage',
      title: 'Démarrage…',
      lines: successLine,
      action: 'start',
    }
  if (job?.state === 'running') {
    if (paused)
      return {
        tone: 'warning',
        icon: 'alert',
        label: 'TMDB · suivi en pause',
        title: 'Suivi en pause',
        lines: [`Lancée ${momentPhrase(job.started_at, now)}`, ...successLine],
        action: 'resume',
      }
    const minutes = Math.floor(
      (now.getTime() - Date.parse(job.started_at)) / 60_000,
    )
    return {
      tone: 'running',
      icon: 'running',
      label: minutes > 0 ? `TMDB en cours · ${minutes} min` : 'TMDB en cours',
      title: 'En cours',
      lines: [`Depuis ${shortMoment(job.started_at, now)}`, ...successLine],
      action: 'start',
    }
  }
  const label = success ? `TMDB · ${shortMoment(success, now)}` : 'TMDB'
  if (job?.state === 'succeeded')
    return {
      tone: 'neutral',
      icon: 'done',
      label,
      title: `Terminée ${momentPhrase(job.finished_at ?? job.started_at, now)}`,
      lines: [],
      action: 'start',
    }
  return {
    tone: 'neutral',
    icon: 'idle',
    label,
    title: success ? 'Terminée' : 'Jamais synchronisée',
    lines: successLine,
    action: 'start',
  }
}

/** What the TMDB menu says about the synchronization of the releases. */
export function upcomingSyncView(state: UpcomingSyncState): UpcomingSyncView {
  const view = describe(state)
  return {
    ...view,
    actionLabel: view.action ? actionLabels[view.action] : '',
  }
}

/** The list was read before the end of this synchronization. */
export function listPredatesSync(
  lastSyncAt: string | null,
  job: AdminUpcomingSyncResponse['job'],
): boolean {
  return (
    job?.state === 'succeeded' &&
    (!lastSyncAt || Date.parse(lastSyncAt) < Date.parse(job.started_at))
  )
}
