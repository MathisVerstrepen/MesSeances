import assert from 'node:assert/strict'
import test from 'node:test'
import { useAdminSyncSchedules } from '../app/composables/useAdminSyncSchedules.ts'
import type {
  AdminSaveSyncScheduleRequest,
  AdminSyncScheduleItem,
  AdminSyncScheduleTarget,
} from '../app/types/api.ts'

function item(
  id: string,
  target: AdminSyncScheduleTarget,
  time: string,
  enabled = true,
): AdminSyncScheduleItem {
  return {
    id,
    target,
    enabled,
    schedule: { kind: 'daily', time },
    next_runs: [],
    history: {
      median_duration_seconds: 60,
      max_duration_seconds: 90,
      recent_runs: [],
    },
  }
}

const failure = (status: number, code = 'unknown') => ({
  status,
  data: { error: { code, message: 'private details' } },
})

/** An API over a list, that refuses the calls named in `refusals`. */
function fakeApi(
  schedules: AdminSyncScheduleItem[],
  available: AdminSyncScheduleTarget[] = ['ugc', 'pathe', 'cgr'],
) {
  const calls: string[] = []
  const refusals = new Map<string, ReturnType<typeof failure>>()
  const server = { schedules, listed: 0 }
  const call = (name: string) => {
    calls.push(name)
    const refusal = refusals.get(name)
    if (refusal) throw refusal
  }
  const store = (
    id: string,
    target: AdminSyncScheduleTarget,
    input: AdminSaveSyncScheduleRequest,
  ) => {
    const saved: AdminSyncScheduleItem = { id, target, ...input, next_runs: [] }
    server.schedules = [
      ...server.schedules.filter((other) => other.id !== id),
      { ...item(id, target, ''), ...saved },
    ]
    return saved
  }
  return {
    calls,
    refusals,
    server,
    adminSyncSchedules: async () => {
      server.listed += 1
      const refusal = refusals.get('list')
      if (refusal) throw refusal
      return { available_targets: available, schedules: server.schedules }
    },
    adminSyncStatus: async () => {
      const refusal = refusals.get('status')
      if (refusal) throw refusal
      return { job: null, runs: [], queue: [] }
    },
    adminCreateSyncSchedule: async (
      target: AdminSyncScheduleTarget,
      input: AdminSaveSyncScheduleRequest,
    ) => {
      call(`create ${target}`)
      return store('99', target, input)
    },
    adminUpdateSyncSchedule: async (
      target: AdminSyncScheduleTarget,
      id: string,
      input: AdminSaveSyncScheduleRequest,
    ) => {
      call(`update ${id}`)
      return store(id, target, input)
    },
    adminDeleteSyncSchedule: async (
      _target: AdminSyncScheduleTarget,
      id: string,
    ) => {
      call(`delete ${id}`)
      server.schedules = server.schedules.filter((other) => other.id !== id)
    },
  }
}

async function loadedPage(
  api = fakeApi([
    item('1', 'ugc', '01:00'),
    item('2', 'pathe', '01:15'),
    item('3', 'cgr', '18:00'),
  ]),
) {
  const page = useAdminSyncSchedules(api)
  await page.load()
  const entry = (key: string) => {
    const found = page.entries.value.find((other) => other.key === key)
    assert.ok(found, key)
    return found
  }
  return { api, page, entry }
}

test('a change is pending until the value is put back', async () => {
  const { page, entry } = await loadedPage()
  page.edit(entry('schedule-1'), { time: '01:05' })
  assert.equal(page.pendingEntries.value.length, 1)
  page.edit(entry('schedule-1'), { time: '01:00' })
  assert.equal(page.pendingEntries.value.length, 0)
})

test('one save sends deletions, then updates, then creations', async () => {
  const { api, page, entry } = await loadedPage()
  page.add('ugc', '05:00')
  page.edit(entry('schedule-2'), { enabled: false })
  page.remove(entry('schedule-3'))
  assert.deepEqual(api.calls, [])
  await page.save()
  assert.deepEqual(api.calls, ['delete 3', 'update 2', 'create ugc'])
  assert.deepEqual(page.saveResult.value, { saved: 3, refused: 0 })
  assert.equal(page.pendingEntries.value.length, 0)
  assert.deepEqual(
    page.entries.value.map((other) => other.persisted?.id).sort(),
    ['1', '2', '99'],
  )
  // The list is read again: it carries the history that a save does not return.
  assert.equal(api.server.listed, 2)
  assert.equal(entry('schedule-2').persisted?.history?.max_duration_seconds, 90)
})

test('a refused change stays pending while the others are saved', async () => {
  const { api, page, entry } = await loadedPage()
  api.refusals.set('update 1', failure(500, 'sync_schedule_failed'))
  page.edit(entry('schedule-1'), { time: '01:05' })
  page.edit(entry('schedule-2'), { time: '01:20' })
  await page.save()
  assert.deepEqual(page.saveResult.value, { saved: 1, refused: 1 })
  assert.deepEqual(
    page.pendingEntries.value.map((other) => other.key),
    ['schedule-1'],
  )
  assert.equal(entry('schedule-1').draft.time, '01:05')
  assert.match(entry('schedule-1').error, /Vos modifications sont conservées/)
  assert.equal(entry('schedule-2').draft.time, '01:20')

  api.refusals.clear()
  await page.save()
  assert.equal(entry('schedule-1').error, '')
  assert.equal(page.pendingEntries.value.length, 0)
})

test('invalid changes are refused without any request', async () => {
  const { api, page, entry } = await loadedPage()
  page.edit(entry('schedule-1'), { time: '25:00' })
  page.edit(entry('schedule-2'), { kind: 'weekly' })
  page.edit(entry('schedule-3'), { kind: 'cron', expression: '* *' })
  await page.save()
  assert.deepEqual(api.calls, [])
  assert.match(entry('schedule-1').error, /HH:MM/)
  assert.match(entry('schedule-2').error, /au moins un jour/)
  assert.match(entry('schedule-3').error, /cinq champs/)
})

test('an unavailable source can only be disabled', async () => {
  const { page, entry } = await loadedPage(
    fakeApi([item('1', 'ugc', '01:00'), item('2', 'cgr', '02:00', false)], []),
  )
  page.edit(entry('schedule-2'), { enabled: true })
  assert.equal(entry('schedule-2').draft.enabled, false)
  page.edit(entry('schedule-1'), { time: '01:05' })
  await page.save()
  assert.match(entry('schedule-1').error, /temporairement indisponible/)
  page.edit(entry('schedule-1'), { enabled: false })
  assert.equal(page.canToggle(entry('schedule-1')), false)
  await page.save()
  assert.equal(page.pendingEntries.value.length, 0)
})

test('schedules deleted from elsewhere: deletion succeeds, an update says so', async () => {
  const { api, page, entry } = await loadedPage()
  api.refusals.set('delete 3', failure(404, 'sync_schedule_not_found'))
  api.refusals.set('update 1', failure(404, 'sync_schedule_not_found'))
  api.server.schedules = [item('2', 'pathe', '01:15')]
  page.remove(entry('schedule-3'))
  page.edit(entry('schedule-1'), { time: '01:05' })
  await page.save()
  assert.deepEqual(
    page.entries.value.map((other) => other.key),
    ['schedule-2', 'schedule-1'],
  )
  assert.match(entry('schedule-1').error, /n’existe plus/)
})

test('an expired session stops the save', async () => {
  const { api, page, entry } = await loadedPage()
  api.refusals.set('update 1', failure(401, 'unauthorized'))
  page.edit(entry('schedule-1'), { time: '01:05' })
  page.edit(entry('schedule-2'), { time: '01:20' })
  await page.save()
  assert.deepEqual(api.calls, ['update 1'])
  assert.equal(page.pendingEntries.value.length, 2)
  assert.equal(page.saving.value, false)
})

test('cancelling restores edits and deletions and drops new schedules', async () => {
  const { page, entry } = await loadedPage()
  page.add('cgr')
  page.edit(entry('schedule-1'), { time: '01:05' })
  page.remove(entry('schedule-2'))
  page.restoreAll()
  assert.equal(page.pendingEntries.value.length, 0)
  assert.equal(page.entries.value.length, 3)
  assert.equal(entry('schedule-1').draft.time, '01:00')
  assert.equal(entry('schedule-2').removed, false)
})

test('the refresh waits for pending changes', async () => {
  const { api, page, entry } = await loadedPage()
  page.edit(entry('schedule-1'), { time: '01:05' })
  await page.refresh()
  assert.equal(api.server.listed, 1)
  page.restoreAll()
  api.server.schedules = [item('1', 'ugc', '03:00')]
  await page.refresh()
  assert.equal(entry('schedule-1').draft.time, '03:00')
  assert.equal(page.entries.value.length, 1)
})

test('an edit made during a refresh wins over its answer', async () => {
  const { api, page, entry } = await loadedPage()
  api.server.schedules = [item('1', 'ugc', '03:00')]
  const refresh = page.refresh()
  page.edit(entry('schedule-1'), { time: '01:05' })
  await refresh
  assert.equal(entry('schedule-1').draft.time, '01:05')
  assert.equal(page.entries.value.length, 3)
})

test('a failed refresh keeps the schedules and can be retried', async () => {
  const { api, page } = await loadedPage()
  api.refusals.set('list', failure(502))
  await page.refresh()
  assert.match(page.loadError.value, /Réessayez/)
  assert.equal(page.entries.value.length, 3)
  api.refusals.clear()
  await page.refresh()
  assert.equal(page.loadError.value, '')
})

test('the first load can fail, and so can the source runs alone', async () => {
  const api = fakeApi([])
  api.refusals.set('list', failure(502))
  api.refusals.set('status', failure(503))
  const page = useAdminSyncSchedules(api)
  await page.refresh()
  assert.equal(page.loaded.value, false)
  assert.notEqual(page.loadError.value, '')
  assert.notEqual(page.syncStatusError.value, '')
})
