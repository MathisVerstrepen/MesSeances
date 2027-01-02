import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminSummaryResponse } from '../app/types/api.ts'
import {
  adminMenuBadge,
  buildAdminHomeRows,
  fitAdminHomeItems,
} from '../app/utils/adminHome.ts'
import { ADMIN_TOOLS, type AdminToolKey } from '../app/utils/adminTools.ts'
import {
  adminSummary,
  failingAdminSummary,
  SUMMARY_NOW,
} from './helpers/adminSummary.ts'

function rowOf(key: AdminToolKey, summary: AdminSummaryResponse) {
  const row = buildAdminHomeRows(summary, SUMMARY_NOW).find(
    (item) => item.tool.key === key,
  )
  assert.ok(row)
  return row
}

const numbers = (key: AdminToolKey, summary = adminSummary()) =>
  Object.fromEntries(
    (rowOf(key, summary).counts ?? []).map(({ label, value }) => [
      label,
      value,
    ]),
  )
const texts = (key: AdminToolKey, summary = adminSummary()) =>
  rowOf(key, summary).items.map(({ title, detail }) => `${title} | ${detail}`)

test('one row per tool, with the numbers of its page', () => {
  assert.deepEqual(
    buildAdminHomeRows(adminSummary(), SUMMARY_NOW).map(({ tool }) => tool.key),
    ADMIN_TOOLS.map(({ key }) => key),
  )
  assert.deepEqual(numbers('sync'), { Échec: 0, 'À regarder': 1 })
  assert.deepEqual(numbers('sources'), { 'Sans séance': 2 })
  assert.deepEqual(numbers('schedules'), {
    'Sans planification': 2,
    'Marge négative': 1,
  })
  assert.deepEqual(numbers('quality'), { Alertes: 102, Importantes: 12 })
  assert.deepEqual(numbers('identities'), {
    'Non résolus': 65,
    'Hors films': 36,
  })
  assert.deepEqual(numbers('releases'), { 'À examiner': 31 })
  assert.deepEqual(numbers('movies'), { 'Sans affiche': 110, Incomplets: 412 })
  assert.deepEqual(numbers('ratings'), { Échec: 1, 'À regarder': 1 })
  // 1 800 px is wide enough.
  assert.deepEqual(numbers('images'), {
    'Sans photo': 1107,
    'Trop petites': 237,
  })
  assert.deepEqual(numbers('locations'), {
    'Sans position': 24,
    'À vérifier': 0,
  })
  assert.deepEqual(numbers('accounts'), {})
})

test('the subtitles give the last run, the next one and the last geocoding', () => {
  assert.equal(
    rowOf('sync', adminSummary()).subtitle,
    '12:15 MK2 · puis ven. 01:00',
  )
  assert.equal(
    rowOf('sync', adminSummary({ sync_schedules: null })).subtitle,
    '12:15 MK2',
  )
  const summary = adminSummary()
  const [first] = summary.sync_schedules?.schedules ?? []
  assert.ok(first && summary.sync_schedules)
  summary.sync_schedules.schedules = [
    { ...first, schedule: { kind: 'daily', time: '16:00' } },
  ]
  assert.equal(rowOf('sync', summary).subtitle, '12:15 MK2 · puis 16:00')
  assert.equal(rowOf('locations', adminSummary()).subtitle, 'Géocodage 23/12')
  assert.equal(rowOf('releases', adminSummary()).subtitle, 'TMDB 00:32')
  assert.equal(rowOf('quality', adminSummary()).subtitle, 'Évaluée 13:02')
  assert.equal(rowOf('ratings', adminSummary()).subtitle, '06:41 AlloCiné')
  assert.deepEqual(texts('releases'), ['King | 25 déc. · 78 séances'])
})

test('a failure comes first with its cause and turns its count red', () => {
  const row = rowOf('sync', failingAdminSummary())
  assert.deepEqual(
    row.counts?.map(({ value, tone }) => [value, tone]),
    [
      [1, 'failed'],
      [1, 'attention'],
    ],
  )
  assert.deepEqual(row.items[0], {
    key: 'cinemovida',
    title: 'Ciné-Movida',
    detail: 'Échec ×3 · 03:52 · invalid movie poster',
    failed: true,
    to: { path: '/admin/sync', query: { source: 'cinemovida' } },
  })
  assert.equal(row.items[1]?.detail, '1 cinéma absent')
})

test('each item says what waits', () => {
  assert.deepEqual(texts('sources'), [
    'Le Foyer | Noirétable · 21/12',
    'Le Star Saint-Exupéry | Strasbourg · jamais',
  ])
  assert.deepEqual(texts('schedules'), [
    'Sites de cinémas | Non planifiée',
    'ArinaSoft | Non planifiée',
    'UGC | Lun. 18:00 · −4 min 24',
  ])
  assert.deepEqual(texts('quality').slice(0, 2), [
    'Café des Images | 1 séance sur 7 jours, contre 69 par semaine d’habitude',
    'Le Cézanne | Absent de sa source',
  ])
  assert.deepEqual(texts('movies'), [
    'Le Noël d’Ernest et Célestine | Date, synopsis',
  ])
  assert.deepEqual(texts('ratings'), [
    'Letterboxd | Accès refusé par le site',
    'UGC | En retard',
  ])
  assert.deepEqual(texts('images'), [
    'Ciné Chaplin | Rive-de-Gier · 437 séances',
    'Utopia Pont-Sainte-Marie | 1 séance',
  ])
  assert.deepEqual(texts('locations'), [
    'Cinéma la Brèche | Sainte-Foy-la-Grande',
  ])
})

test('only a screening within a week is marked', () => {
  assert.deepEqual(
    rowOf('identities', adminSummary()).items.map(({ soon, detail }) => [
      soon,
      detail,
    ]),
    [
      ['26 déc.', 'Paris'],
      [undefined, '29 janv. 2027 · Villerupt'],
      [undefined, ''],
    ],
  )
})

test('links open one record or the list of the number', () => {
  const summary = adminSummary()
  const item = (key: AdminToolKey, index = 0) =>
    rowOf(key, summary).items[index]?.to
  assert.deepEqual(item('identities'), {
    path: '/admin/tmdb-matches',
    query: { film: 'pathe:dada-57398' },
  })
  assert.deepEqual(item('schedules')?.query, { schedule: 'source-cinemasites' })
  assert.deepEqual(item('schedules', 2)?.query, { schedule: 'schedule-101' })
  assert.deepEqual(item('sources')?.query, {
    etat: 'sans-seance',
    cinema: 'ticketingcine-EMS0002',
  })
  assert.deepEqual(item('quality')?.query, { alerte: '1' })
  assert.deepEqual(item('ratings')?.query, { site: 'letterboxd' })
  for (const row of buildAdminHomeRows(summary, SUMMARY_NOW))
    for (const { to } of [...(row.counts ?? []), ...row.items])
      assert.equal(to.path, row.tool.path)
})

test('a part the API could not read only silences its own row', () => {
  const rows = buildAdminHomeRows(adminSummary({ movies: null }), SUMMARY_NOW)
  assert.deepEqual(
    rows.filter(({ counts }) => counts === null).map(({ tool }) => tool.key),
    ['movies'],
  )
  assert.equal(
    adminMenuBadge(rowOf('movies', adminSummary({ movies: null }))),
    null,
  )
})

test('a failure takes the place of two items', () => {
  const { items } = rowOf('sync', failingAdminSummary())
  const many = [items[0]!, items[1]!, items[1]!, items[1]!, items[1]!]
  assert.equal(fitAdminHomeItems(many, 5).length, 4)
  assert.equal(fitAdminHomeItems(many, 4).length, 3)
  assert.equal(fitAdminHomeItems(many, 1).length, 0)
  assert.equal(fitAdminHomeItems(many, 0).length, 0)
})

test('the menu shows one number per tool, the failures before the rest', () => {
  const badge = (key: AdminToolKey, summary = adminSummary()) => {
    const shown = adminMenuBadge(rowOf(key, summary))
    return shown && `${shown.value} ${shown.label} (${shown.tone})`
  }
  assert.equal(badge('sync'), '1 à regarder (attention)')
  assert.equal(badge('sync', failingAdminSummary()), '1 échec (failed)')
  assert.equal(badge('sources'), '2 sans séance (attention)')
  assert.equal(badge('schedules'), '3 à revoir (attention)')
  assert.equal(badge('quality'), '102 alertes (attention)')
  assert.equal(badge('identities'), '101 à identifier (stock)')
  assert.equal(badge('releases'), '31 à examiner (stock)')
  assert.equal(badge('movies'), '412 incomplets (stock)')
  assert.equal(badge('ratings'), '1 échec (failed)')
  assert.equal(badge('images'), '1107 sans photo (stock)')
  assert.equal(badge('locations'), '24 sans position (attention)')
  assert.equal(badge('accounts'), null)
})
