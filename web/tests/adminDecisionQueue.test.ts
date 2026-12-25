import assert from 'node:assert/strict'
import test from 'node:test'
import {
  createDecisionQueue,
  type DecisionInput,
} from '../app/utils/adminDecisionQueue.ts'

class RequestError extends Error {
  readonly status: number

  constructor(status: number) {
    super(`HTTP ${status}`)
    this.status = status
  }
}

interface Pending {
  key: string
  version: number
  resolve: () => void
  reject: (cause: Error) => void
}

async function settle() {
  for (let index = 0; index < 12; index += 1) await Promise.resolve()
}

/** A queue whose requests are answered by the test, over versioned entries. */
function harness(keys: string[]) {
  const versions = new Map(keys.map((key) => [key, 1]))
  const sent: Pending[] = []
  const events: string[] = []
  let refreshed = () => {}
  const queue = createDecisionQueue({
    describeError: (cause) =>
      cause instanceof Error ? cause.message : 'inconnue',
    isConflict: (cause) =>
      cause instanceof RequestError && [404, 409].includes(cause.status),
    refresh: async () => {
      events.push('refresh')
      refreshed()
    },
    dropped: (job) => events.push(`dropped ${job.label}`),
    idle: () => events.push('idle'),
  })
  const input = (key: string, more: Partial<DecisionInput> = {}) => ({
    keys: [key],
    label: key,
    prepare: () => {
      const version = versions.get(key)
      if (!version) return null
      return () =>
        new Promise<void>((resolve, reject) => {
          sent.push({ key, version, resolve, reject })
        })
    },
    saved: () => {
      events.push(`saved ${key}`)
    },
    ...more,
  })
  return {
    queue,
    versions,
    sent,
    events,
    input,
    onRefresh: (change: () => void) => {
      refreshed = change
    },
    states: () => queue.jobs.value.map(({ label, state }) => [label, state]),
  }
}

test('sends decisions one at a time and in order, without blocking the next ones', async () => {
  const { queue, sent, events, input, states } = harness(['a', 'b'])
  assert.equal(queue.enqueue(input('a')), true)
  assert.equal(queue.enqueue(input('b')), true)
  assert.deepEqual(states(), [
    ['a', 'sending'],
    ['b', 'queued'],
  ])
  assert.equal(queue.sending.value, 2)
  assert.equal(sent.length, 1)
  sent[0]!.resolve()
  await settle()
  assert.deepEqual(states(), [['b', 'sending']])
  sent[1]!.resolve()
  await settle()
  assert.deepEqual(states(), [])
  assert.deepEqual(events, ['saved a', 'saved b', 'idle'])
})

test('never sends two decisions about the same film', async () => {
  const { queue, sent, input } = harness(['a', 'b'])
  assert.equal(queue.enqueue(input('a')), true)
  assert.equal(queue.enqueue(input('a')), false)
  assert.equal(queue.enqueue(input('b', { keys: ['b', 'a'] })), false)
  assert.equal(queue.enqueue(input('unknown')), false)
  assert.equal(queue.enqueue(input('b', { keys: [] })), false)
  sent[0]!.reject(new RequestError(500))
  await settle()
  assert.equal(queue.enqueue(input('a')), false, 'a failure waits for a choice')
  assert.equal(sent.length, 1)
})

test('keeps a failure to retry or give up, and goes on with the others', async () => {
  const { queue, sent, events, input, states } = harness(['a', 'b'])
  queue.enqueue(input('a'))
  queue.enqueue(input('b'))
  sent[0]!.reject(new RequestError(500))
  await settle()
  assert.deepEqual(states(), [
    ['a', 'failed'],
    ['b', 'sending'],
  ])
  assert.equal(queue.failed.value[0]!.error, 'HTTP 500')
  assert.equal(queue.sending.value, 1)
  assert.equal(events.includes('refresh'), false)
  sent[1]!.reject(new RequestError(502))
  await settle()
  queue.retry([queue.jobByKey.value.get('a')!.id])
  await settle()
  assert.deepEqual(states(), [
    ['a', 'sending'],
    ['b', 'failed'],
  ])
  queue.discard(queue.jobByKey.value.get('a')!.id)
  assert.equal(queue.jobs.value.length, 2, 'one being sent cannot be given up')
  sent[2]!.resolve()
  await settle()
  queue.discard(queue.jobByKey.value.get('b')!.id)
  assert.deepEqual(states(), [])
  assert.equal(queue.enqueue(input('b')), true, 'its film can be decided again')
})

test('reads the lists again on a conflict and retries on the new version', async () => {
  const { queue, versions, sent, events, input, onRefresh, states } = harness([
    'a',
  ])
  onRefresh(() => versions.set('a', 2))
  queue.enqueue(input('a'))
  sent[0]!.reject(new RequestError(409))
  await settle()
  assert.deepEqual(states(), [['a', 'failed']])
  assert.equal(events[0], 'refresh')
  assert.equal(sent.length, 1, 'a conflict is never resent by itself')
  queue.retry()
  await settle()
  assert.equal(sent[1]!.version, 2)
})

test('drops a decision that has no object left', async () => {
  const { queue, versions, sent, events, input, onRefresh, states } = harness([
    'a',
    'b',
  ])
  onRefresh(() => versions.delete('a'))
  queue.enqueue(input('a'))
  sent[0]!.reject(new RequestError(404))
  await settle()
  assert.deepEqual(states(), [])
  assert.deepEqual(events, ['refresh', 'dropped a', 'idle'])

  queue.enqueue(input('b'))
  sent[1]!.reject(new RequestError(500))
  await settle()
  versions.delete('b')
  queue.retry()
  assert.deepEqual(states(), [])
  assert.equal(events.includes('dropped b'), true)
})

test('keeps a film locked until its list shows the saved version', async () => {
  const { queue, sent, input, states } = harness(['a'])
  let shown = () => {}
  queue.enqueue(
    input('a', {
      saved: () =>
        new Promise<void>((resolve) => {
          shown = resolve
        }),
    }),
  )
  sent[0]!.resolve()
  await settle()
  assert.deepEqual(states(), [['a', 'sending']])
  assert.equal(queue.enqueue(input('a')), false)
  shown()
  await settle()
  assert.deepEqual(states(), [])
})

test('does nothing more once the page is left', async () => {
  const { queue, sent, events, input } = harness(['a', 'b'])
  queue.enqueue(input('a'))
  queue.enqueue(input('b'))
  queue.stop()
  sent[0]!.resolve()
  await settle()
  assert.equal(sent.length, 1)
  assert.deepEqual(events, [])
  assert.equal(queue.enqueue(input('b')), false)
})
