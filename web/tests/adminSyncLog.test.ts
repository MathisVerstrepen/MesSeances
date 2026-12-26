import assert from 'node:assert/strict'
import test from 'node:test'
import { hasAdminSyncLog, joinAdminSyncLog } from '../app/utils/adminSyncLog.ts'
import { readJournalLine } from '../app/utils/adminSyncOverviewJournal.ts'
import * as journal from '../app/utils/adminSyncOverviewJournal.ts'
import { renderVue } from './helpers/renderVue.ts'

test('joins log lines in backend order with one newline', () => {
  const lines = [
    'ts=2026-08-26T07:57:05Z level=info provider=ugc event=provider_started',
    'ts=2026-08-26T07:57:06Z level=error provider=ugc event=provider_failed',
  ]

  assert.equal(hasAdminSyncLog(lines), true)
  assert.equal(joinAdminSyncLog(lines), `${lines[0]}\n${lines[1]}`)
})

test('reports an absent or empty log without fabricating text', () => {
  assert.equal(hasAdminSyncLog(undefined), false)
  assert.equal(joinAdminSyncLog(undefined), '')
  assert.equal(hasAdminSyncLog([]), false)
  assert.equal(joinAdminSyncLog([]), '')
})

test('keeps log text literal', () => {
  const line = '<script>alert("journal")</script>'

  assert.equal(joinAdminSyncLog([line]), line)
})

const HOSTILE = [
  '<script>alert("journal")</script>',
  '<img src=x onerror=alert(1)>',
  'ts=2026-12-23T02:52:01Z level=error event=provider_failed requests=8 cinemas=1 message="La récupération a échoué." detail="GET https://www.ocine.fr/maubeuge/seances/; <b>attempt</b>; proxyconnect tcp: connection refused"',
]

function renderJournal(shownDetail = '') {
  return renderVue(
    'components/admin/AdminSyncOverviewJournal.vue',
    { log: HOSTILE, attempt: ', essai 1/3', shownDetail },
    {
      '~/utils/adminSyncLog': { joinAdminSyncLog },
      '~/utils/adminSyncOverviewJournal': journal,
    },
  )
}

test('the journal escapes hostile operational log HTML', async () => {
  const html = await renderJournal()
  assert.match(
    html,
    /&lt;script&gt;alert\(&quot;journal&quot;\)&lt;\/script&gt;/,
  )
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/)
  assert.match(
    html,
    /GET https:\/\/www\.ocine\.fr\/maubeuge\/seances\/; &lt;b&gt;attempt&lt;\/b&gt;; proxyconnect tcp: connection refused/,
  )
  assert.doesNotMatch(html, /<script\b|<img\b|<b>/)
})

test('the journal does not repeat the cause shown above it', async () => {
  const { detail } = readJournalLine(HOSTILE[2]!)
  assert.doesNotMatch(await renderJournal(detail), /proxyconnect/)
})

test('a line is read for the reader, and kept whole when it cannot be', () => {
  assert.deepEqual(readJournalLine(HOSTILE[2]!), {
    time: '03:52:01',
    message: 'La récupération a échoué.',
    counters: '8 requêtes, 1 cinéma',
    detail:
      'GET https://www.ocine.fr/maubeuge/seances/; <b>attempt</b>; proxyconnect tcp: connection refused',
    error: true,
  })
  assert.deepEqual(readJournalLine('texte libre'), {
    time: '',
    message: 'texte libre',
    counters: '',
    detail: '',
    error: false,
  })
  assert.equal(
    readJournalLine(
      'ts=2026-12-23T02:52:01Z level=info http_status=403 attempt=2/4 message="Un \\"mot\\""',
    ).message,
    'Un "mot"',
  )
})
