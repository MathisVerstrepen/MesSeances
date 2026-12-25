import { computed, shallowRef } from 'vue'

/** A decision already bound to the version of the film it was taken on. */
export type DecisionRequest = () => Promise<void>

export interface DecisionInput {
  /** Films or groups the decision is about: one decision at a time for each. */
  keys: readonly string[]
  /** What failed, for the administrator: a film title or a group. */
  label: string
  /**
   * Binds the decision to what the lists show now, or null when there is
   * nothing left to decide. Called again for a retry, on the refreshed lists.
   */
  prepare: () => DecisionRequest | null
  /**
   * The decision is saved. The job leaves the queue once this is done, so a
   * list to read again stays locked until it shows the new version.
   */
  saved?: () => void | Promise<void>
}

export interface DecisionJob extends DecisionInput {
  id: number
  state: 'queued' | 'sending' | 'failed'
  error: string
  request: DecisionRequest
}

export interface DecisionQueueOptions {
  describeError: (cause: unknown) => string
  /** Another change got there first: the lists must be read again. */
  isConflict: (cause: unknown) => boolean
  refresh: () => Promise<void>
  /** A refused decision has no object left after the refresh. */
  dropped: (job: DecisionJob) => void
  /** Nothing is being sent any more. */
  idle: () => void
}

/**
 * Sends decisions one by one in the background. The API applies them under a
 * lock, so sending several at once would only make them wait there.
 */
export function createDecisionQueue(options: DecisionQueueOptions) {
  const jobs = shallowRef<readonly DecisionJob[]>([])
  let nextId = 0
  let pumping = false
  let stopped = false

  const failed = computed(() =>
    jobs.value.filter((job) => job.state === 'failed'),
  )
  const sending = computed(() => jobs.value.length - failed.value.length)
  const jobByKey = computed(() => {
    const byKey = new Map<string, DecisionJob>()
    for (const job of jobs.value)
      for (const key of job.keys) byKey.set(key, job)
    return byKey
  })

  function update(id: number, change: Partial<DecisionJob>) {
    jobs.value = jobs.value.map((job) =>
      job.id === id ? { ...job, ...change } : job,
    )
  }

  function remove(id: number) {
    jobs.value = jobs.value.filter((job) => job.id !== id)
  }

  async function send(job: DecisionJob) {
    try {
      await job.request()
      if (stopped) return
      await job.saved?.()
      if (stopped) return
      remove(job.id)
    } catch (error) {
      if (stopped) return
      const message = options.describeError(error)
      if (options.isConflict(error)) {
        await options.refresh()
        if (stopped) return
        if (!job.prepare()) {
          remove(job.id)
          options.dropped(job)
          return
        }
      }
      update(job.id, { state: 'failed', error: message })
    }
  }

  async function pump() {
    if (pumping) return
    pumping = true
    for (;;) {
      const job = jobs.value.find((item) => item.state === 'queued')
      if (!job || stopped) break
      update(job.id, { state: 'sending' })
      await send(job)
    }
    pumping = false
    if (!stopped) options.idle()
  }

  /** False when one of the films already has a decision, or has none left. */
  function enqueue(input: DecisionInput): boolean {
    if (stopped || !input.keys.length) return false
    if (input.keys.some((key) => jobByKey.value.has(key))) return false
    const request = input.prepare()
    if (!request) return false
    jobs.value = [
      ...jobs.value,
      { ...input, id: ++nextId, state: 'queued', error: '', request },
    ]
    void pump()
    return true
  }

  /** Sends failed decisions again, on the version the lists show now. */
  function retry(ids: readonly number[] = failed.value.map((job) => job.id)) {
    for (const job of failed.value.filter((item) => ids.includes(item.id))) {
      const request = job.prepare()
      if (request) {
        update(job.id, { state: 'queued', error: '', request })
      } else {
        remove(job.id)
        options.dropped(job)
      }
    }
    void pump()
  }

  /** Gives up a failed decision: its film is to decide again. */
  function discard(id: number) {
    if (failed.value.some((job) => job.id === id)) remove(id)
  }

  function stop() {
    stopped = true
  }

  return { jobs, failed, sending, jobByKey, enqueue, retry, discard, stop }
}

export type DecisionQueue = ReturnType<typeof createDecisionQueue>
