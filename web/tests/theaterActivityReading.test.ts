import assert from 'node:assert/strict'
import test from 'node:test'
import { ref } from 'vue'
import type {
  ActivityReadingSnapshot,
  ActivityVisit,
} from '../app/types/cinemaFollows.ts'
import {
  deferred,
  fixture,
  settle,
  snapshot,
} from './helpers/cinemaFollowsHarness.ts'

function readingSnapshot(
  manual: boolean,
  states: ReadonlyMap<string, boolean>,
  ids: string[],
): ActivityReadingSnapshot {
  return {
    reading: {
      username: 'alice',
      manual_reading: manual,
      last_read_event_id: '0',
    },
    items: ids.map((event_id) => ({
      username: 'alice',
      event_id,
      consulted: states.get(event_id) ?? false,
    })),
  }
}

test('only a followed cinema reads the account reading state, and follows its loaded activity', async () => {
  const f = await fixture()
  try {
    const reads: string[][] = []
    f.setReading(async (ids) => {
      reads.push(ids)
      return readingSnapshot(false, new Map(), ids)
    })
    f.admit()
    await settle()
    const items = ref([{ event_id: '5' }, { event_id: '4' }])
    const page = await f.mountTheaterReading('ugc-1', items)
    assert.equal(page.mode.value, 'own')
    assert.deepEqual(reads, [])
    await f.follows.save(['ugc-1'], true)
    await settle()
    assert.equal(page.mode.value, 'auto')
    assert.deepEqual(reads, [['5', '4']])
    items.value = [...items.value, { event_id: '3' }]
    await settle()
    assert.deepEqual(reads.at(-1), ['5', '4', '3'])
    await f.follows.save(['ugc-1'], false)
    await settle()
    assert.equal(page.mode.value, 'own')
    assert.deepEqual({ ...page.consulted.value }, {})
  } finally {
    f.stop()
  }
})

test('manual reading on a followed cinema toggles shared states and publishes them', async () => {
  const f = await fixture()
  try {
    f.setReadingMode(true)
    f.setConsulted('5', true)
    f.setSnapshot(snapshot('1', ['ugc-1']))
    f.admit()
    await settle()
    const page = await f.mountTheaterReading(
      'ugc-1',
      ref([{ event_id: '5' }, { event_id: '4' }]),
    )
    assert.equal(page.mode.value, 'manual')
    assert.deepEqual({ ...page.consulted.value }, { '5': true, '4': false })
    await page.toggle('4')
    assert.deepEqual({ ...page.consulted.value }, { '5': true, '4': true })
    // Unknown states never write.
    await page.toggle('9')
    assert.deepEqual(
      f.readingPosts.map((post) => ({ ...post.input })),
      [{ expected_username: 'alice', event_id: '4', consulted: 'true' }],
    )
    assert.deepEqual(f.messages, ['activity-visited'])
    assert.equal(page.pending.value, '')
  } finally {
    f.stop()
  }
})

test('a read started before a manual toggle is discarded and read again', async () => {
  const f = await fixture()
  try {
    const server = new Map([['5', true]])
    const held = deferred<ActivityReadingSnapshot>()
    let hold = false
    f.setReading(async (ids) => {
      if (hold) {
        hold = false
        return held.promise
      }
      return readingSnapshot(true, server, ids)
    })
    f.setSaveRead(async (input) => {
      server.set(input.event_id, input.consulted === 'true')
      return {
        username: input.expected_username,
        event_id: input.event_id,
        consulted: input.consulted === 'true',
      }
    })
    f.setSnapshot(snapshot('1', ['ugc-1']))
    f.admit()
    await settle()
    const items = ref([{ event_id: '5' }])
    const page = await f.mountTheaterReading('ugc-1', items)
    assert.equal(page.consulted.value['5'], true)
    hold = true
    items.value = [{ event_id: '5' }, { event_id: '4' }]
    await settle()
    await page.toggle('5')
    held.resolve(readingSnapshot(true, new Map([['5', true]]), ['5', '4']))
    await settle()
    await settle()
    assert.deepEqual({ ...page.consulted.value }, { '5': false, '4': false })
  } finally {
    f.stop()
  }
})

test('visits keep cinema page visits and publish only shared feeds', async () => {
  const f = await fixture()
  try {
    f.setVisit(async (input) => {
      const visit: ActivityVisit = {
        username: input.expected_username!,
        scope: input.scope!,
        previous_last_event_id: '3',
      }
      if (input.scope === 'followed')
        visit.previous_theater_last_event_ids = { 'cinema-a': '7' }
      return visit
    })
    f.admit()
    await settle()
    const feed = await f.mountVisit('followed', [{ event_id: '9' }], false)
    assert.equal(feed.previousLastEventID.value, '3')
    assert.deepEqual(
      { ...feed.previousTheaterLastEventIDs.value },
      {
        'cinema-a': '7',
      },
    )
    assert.deepEqual(f.messages, ['activity-visited'])
    const own = await f.mountVisit('theater:ugc-2', [{ event_id: '9' }], false)
    assert.equal(own.previousLastEventID.value, '3')
    assert.deepEqual({ ...own.previousTheaterLastEventIDs.value }, {})
    assert.deepEqual(f.messages, ['activity-visited'])
    await f.mountVisit('theater:ugc-1', [{ event_id: '9' }], true)
    assert.deepEqual(f.messages, ['activity-visited', 'activity-visited'])
    f.setVisit(async (input) => ({
      username: input.expected_username!,
      scope: input.scope!,
      previous_last_event_id: '3',
      previous_theater_last_event_ids: { 'cinema-a': '07' },
    }))
    const invalid = await f.mountVisit('followed', [{ event_id: '9' }], false)
    assert.equal(invalid.error.value, true)
    assert.equal(invalid.previousLastEventID.value, null)
  } finally {
    f.stop()
  }
})
