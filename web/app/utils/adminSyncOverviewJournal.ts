import { formatCount } from './adminTmdbReview.ts'

export interface JournalLine {
  time: string
  message: string
  /** `HTTP 403, 26 requêtes`. */
  counters: string
  /** Technical cause, as the connector gave it. */
  detail: string
  error: boolean
}

const FIELD = /([a-z_]+)=("(?:[^"\\]|\\.)*"|\S+)/g
const COUNTERS: [key: string, one: string, many: string][] = [
  ['requests', 'requête', 'requêtes'],
  ['cinemas', 'cinéma', 'cinémas'],
  ['movies', 'film', 'films'],
  ['dates', 'date', 'dates'],
  ['showtimes', 'séance', 'séances'],
  ['skipped', 'ignoré', 'ignorés'],
]

const timeFormatter = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})

function unquote(value: string): string {
  if (!value.startsWith('"')) return value
  try {
    return String(JSON.parse(value))
  } catch {
    // Go escapes a few characters that JSON does not know.
    return value.slice(1, -1).replaceAll(/\\(["\\])/g, '$1')
  }
}

/**
 * One line of the operational log, for reading; « Copier » gives the original.
 * A line without a message is shown as it is.
 */
export function readJournalLine(line: string): JournalLine {
  const fields = new Map<string, string>()
  for (const [, key = '', value = ''] of line.matchAll(FIELD))
    if (!fields.has(key)) fields.set(key, unquote(value))
  const message = fields.get('message')
  const instant = Date.parse(fields.get('ts') ?? '')
  if (!message || Number.isNaN(instant))
    return { time: '', message: line, counters: '', detail: '', error: false }
  const status = fields.get('http_status')
  const attempt = fields.get('attempt')
  return {
    time: timeFormatter.format(instant),
    message,
    counters: [
      status ? `HTTP ${status}` : '',
      attempt ? `tentative ${attempt}` : '',
      ...COUNTERS.map(([key, one, many]) => {
        const count = Number(fields.get(key))
        return fields.has(key) && Number.isFinite(count)
          ? `${formatCount(count)} ${count > 1 ? many : one}`
          : ''
      }),
    ]
      .filter(Boolean)
      .join(', '),
    detail: fields.get('detail') ?? '',
    error: fields.get('level') === 'error',
  }
}
