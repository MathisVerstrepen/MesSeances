import { computed, ref } from 'vue'
import type {
  AdminTheater,
  AdminTheaterImageResult,
  ImageFocus,
} from '../types/api.ts'
import { sameFocus } from '../utils/adminCinemaFraming.ts'

/** A photo read by the browser, not sent yet. */
export interface AdminCinemaPhoto {
  file: File
  /** Name of the file it came from. */
  name: string
  width: number
  height: number
  /** Object URLs of the photo and of its small copy for lists. */
  url: string
  thumbnail: string
}

export type AdminCinemaChangeKind =
  | 'photo'
  | 'link'
  | 'focus'
  | 'remove'
  /** A file that cannot be sent: it stays listed with its reason. */
  | 'unreadable'
type SentKind = Exclude<AdminCinemaChangeKind, 'unreadable'>
export type AdminCinemaChangeState = 'ready' | 'waiting' | 'sending' | 'failed'

/** What is to be saved for one cinema, or for none yet. */
export interface AdminCinemaChange {
  id: number
  kind: AdminCinemaChangeKind
  /** Public ID of the cinema; null for a file still to be associated. */
  cinema: string | null
  /** Revision of the photo this change replaces, to detect another edit. */
  revision: number
  /** Name of the file or address of the link. */
  source: string
  photo: AdminCinemaPhoto | null
  /** Null keeps the default framing. */
  focus: ImageFocus | null
  state: AdminCinemaChangeState
  progress: number | null
  error: string
}

export interface AdminCinemaChangesOptions {
  find: (cinema: string) => AdminTheater | undefined
  /** Sends one change; the API processes a single photo at a time. */
  send: (
    change: AdminCinemaChange,
    cinema: AdminTheater,
    onProgress: (percent: number | null) => void,
  ) => Promise<AdminTheaterImageResult>
  apply: (cinema: string, result: AdminTheaterImageResult) => void
  /** Reads the list again after a conflict. */
  refresh: () => Promise<boolean>
  errorCode: (cause: unknown) => string | undefined
  errorMessage: (cause: unknown) => string
  release: (photo: AdminCinemaPhoto) => void
  wait: (milliseconds: number) => Promise<void>
}

const BUSY_ATTEMPTS = 5

export function isSendable(change: AdminCinemaChange): boolean {
  return (
    change.cinema !== null &&
    change.kind !== 'unreadable' &&
    (change.state === 'ready' || change.state === 'failed')
  )
}

export function isInFlight(change: AdminCinemaChange): boolean {
  return change.state === 'waiting' || change.state === 'sending'
}

/** Changes of the cinema photos and the queue that sends them one by one. */
export function useAdminCinemaChanges(options: AdminCinemaChangesOptions) {
  const changes = ref<AdminCinemaChange[]>([])
  /** Changes saved since the last send started. */
  const saved = ref<{ cinema: string; kind: SentKind }[]>([])
  const byCinema = computed(
    () =>
      new Map(
        changes.value.flatMap((change) =>
          change.cinema === null ? [] : [[change.cinema, change] as const],
        ),
      ),
  )
  const sendable = computed(() => changes.value.filter(isSendable))
  const inFlight = computed(() => changes.value.filter(isInFlight))
  let nextID = 1
  let running: Promise<void> | null = null

  function get(id: number): AdminCinemaChange | undefined {
    return changes.value.find((change) => change.id === id)
  }

  function drop(change: AdminCinemaChange) {
    if (!get(change.id)) return
    if (change.photo) options.release(change.photo)
    changes.value = changes.value.filter(({ id }) => id !== change.id)
  }

  function add(
    change: Partial<AdminCinemaChange> &
      Pick<AdminCinemaChange, 'kind' | 'cinema'>,
  ): AdminCinemaChange {
    const entry: AdminCinemaChange = {
      id: nextID++,
      revision: change.cinema
        ? (options.find(change.cinema)?.image_revision ?? 0)
        : 0,
      source: '',
      photo: null,
      focus: null,
      state: 'ready',
      progress: null,
      error: '',
      ...change,
    }
    changes.value.push(entry)
    return changes.value.at(-1)!
  }

  /** Puts a change in place of the previous one of its cinema, unless it is being sent. */
  function replace(
    cinema: string,
    change: Partial<AdminCinemaChange> & Pick<AdminCinemaChange, 'kind'>,
  ): AdminCinemaChange | null {
    const previous = byCinema.value.get(cinema)
    if (previous) {
      if (isInFlight(previous)) return null
      drop(previous)
    }
    return add({ ...change, cinema })
  }

  function setPhoto(cinema: string, photo: AdminCinemaPhoto) {
    return replace(cinema, { kind: 'photo', photo, source: photo.name })
  }

  /** Adds a file of a batch, for its cinema unless that one already has a change. */
  function addPhoto(photo: AdminCinemaPhoto, cinema: string | null) {
    return add({
      kind: 'photo',
      photo,
      source: photo.name,
      cinema: cinema !== null && byCinema.value.has(cinema) ? null : cinema,
    })
  }

  function addUnreadable(source: string, error: string) {
    return add({ kind: 'unreadable', cinema: null, source, error })
  }

  function associate(id: number, cinema: string | null): boolean {
    const change = get(id)
    if (!change || change.kind !== 'photo' || isInFlight(change)) return false
    if (cinema !== null && byCinema.value.has(cinema)) return false
    Object.assign(change, {
      cinema,
      revision: cinema ? (options.find(cinema)?.image_revision ?? 0) : 0,
      state: 'ready',
      error: '',
    })
    return true
  }

  /** Point chosen for the photo to send, or for the saved one. */
  function setFocus(cinema: string, focus: ImageFocus | null) {
    const change = byCinema.value.get(cinema)
    if (change?.kind === 'photo') {
      if (!isInFlight(change)) change.focus = focus
      return
    }
    const image = options.find(cinema)?.image
    if (!image || (change && isInFlight(change))) return
    if (sameFocus(focus, image.focus)) {
      if (change) drop(change)
    } else if (change?.kind === 'focus') change.focus = focus
    else replace(cinema, { kind: 'focus', focus })
  }

  function remove(id: number) {
    const change = get(id)
    if (change && !isInFlight(change)) drop(change)
  }

  function clear() {
    for (const change of changes.value.filter((item) => !isInFlight(item)))
      drop(change)
  }

  async function attempt(change: AdminCinemaChange, cinema: AdminTheater) {
    for (let count = 1; ; count++) {
      try {
        return await options.send(change, cinema, (percent) => {
          change.progress = percent
        })
      } catch (cause) {
        // Another tab or client may be sending a photo too.
        if (
          options.errorCode(cause) !== 'cinema_image_busy' ||
          count >= BUSY_ATTEMPTS
        )
          throw cause
        change.progress = null
        await options.wait(count * 1000)
      }
    }
  }

  async function sendOne(change: AdminCinemaChange) {
    change.state = 'sending'
    change.progress = null
    const { cinema, kind } = change
    const item = cinema === null ? undefined : options.find(cinema)
    if (cinema === null || kind === 'unreadable' || !item) {
      change.state = 'failed'
      change.error = 'Ce cinéma n’est plus disponible.'
      return
    }
    try {
      const result = await attempt(change, item)
      options.apply(cinema, result)
      saved.value.push({ cinema, kind })
      drop(change)
    } catch (cause) {
      change.error = options.errorMessage(cause)
      if (options.errorCode(cause) === 'cinema_image_conflict') {
        const refreshed = await options.refresh()
        const revision = options.find(cinema)?.image_revision
        // Sending again then replaces the photo now shown.
        if (refreshed && revision !== undefined) change.revision = revision
        change.error = refreshed
          ? 'Cette photo a été modifiée ailleurs. Vérifiez la photo actuelle, puis réessayez.'
          : 'Cette photo a été modifiée ailleurs. Actualisez la liste avant de réessayer.'
      }
      change.state = 'failed'
      change.progress = null
    }
  }

  async function run() {
    for (;;) {
      const next = changes.value.find(({ state }) => state === 'waiting')
      if (!next) return
      await sendOne(next)
    }
  }

  /** Queues changes; resolves once nothing is left to send. */
  function send(ids: readonly number[]): Promise<void> {
    if (!running) saved.value = []
    for (const id of ids) {
      const change = get(id)
      if (!change || !isSendable(change)) continue
      change.state = 'waiting'
      change.error = ''
    }
    running ??= run().finally(() => {
      running = null
    })
    return running
  }

  function dispose() {
    for (const { photo } of changes.value) if (photo) options.release(photo)
    // Nothing left to send: the queue stops after the request under way.
    changes.value = []
  }

  return {
    changes,
    saved,
    byCinema,
    sendable,
    inFlight,
    get,
    setPhoto,
    addPhoto,
    addUnreadable,
    associate,
    replace,
    setFocus,
    remove,
    clear,
    send,
    dispose,
  }
}

export type AdminCinemaChanges = ReturnType<typeof useAdminCinemaChanges>
