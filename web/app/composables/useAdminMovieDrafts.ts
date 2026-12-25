import { computed, reactive, readonly, ref, shallowReactive } from 'vue'
import type {
  AdminMovieField,
  AdminMovieItem,
  AdminMoviePatchRequest,
  AdminMoviesQuery,
  AdminMoviesResponse,
} from '../types/api.ts'
import {
  buildAdminMoviePatch,
  changedAdminMovieFields,
  isAdminMovieDraftDirty,
  isOlderAdminMovie,
  rebaseAdminMovieDraft,
  stageAdminMovieOverride,
  stageAdminMovieRestore,
  validateAdminMovieDraft,
  type AdminMovieDraft,
  type AdminMovieDraftValue,
  type AdminMovieValidationErrors,
} from '../utils/adminMovies.ts'

export interface AdminMovieDraftsApi {
  update: (id: string, patch: AdminMoviePatchRequest) => Promise<AdminMovieItem>
  /** Reads a movie again after a conflict; null when it is no longer listed. */
  find: (item: AdminMovieItem) => Promise<AdminMovieItem | null>
  isConflict: (error: Error) => boolean
  errorMessage: (error: Error) => string
}

export interface AdminMovieConflict {
  /** False when the movie could not be read again, for example once merged. */
  found: boolean
  changedFields: AdminMovieField[]
}

/**
 * There is no route for one movie: look for its title, then among the last
 * changes in case the title is what changed.
 */
export async function findAdminMovie(
  list: (query: AdminMoviesQuery) => Promise<AdminMoviesResponse>,
  item: AdminMovieItem,
): Promise<AdminMovieItem | null> {
  const page = { limit: 100, offset: 0, override_status: 'all' } as const
  const queries: AdminMoviesQuery[] = [
    { ...page, search: item.values.title, sort: 'id', direction: 'asc' },
    { ...page, sort: 'updated_at', direction: 'desc' },
  ]
  for (const query of queries) {
    const { items } = await list(query)
    const found = items.find(({ id }) => id === item.id)
    if (found) return found
  }
  return null
}

/** Pending changes of the movie editor, kept per movie until saved. */
export function useAdminMovieDrafts(api: AdminMovieDraftsApi) {
  const items = shallowReactive(new Map<string, AdminMovieItem>())
  const drafts = shallowReactive(new Map<string, AdminMovieDraft>())
  const validation = shallowReactive(
    new Map<string, AdminMovieValidationErrors>(),
  )
  const errors = reactive(new Map<string, string>())
  const conflicts = shallowReactive(new Map<string, AdminMovieConflict>())
  const pending = reactive(new Set<string>())
  const progress = ref<{ done: number; total: number } | null>(null)
  const dirtyIds = computed(() => [...drafts.keys()])

  /** Keeps the newest version of a movie and returns it. */
  function remember(item: AdminMovieItem): AdminMovieItem {
    const known = items.get(item.id)
    if (known && isOlderAdminMovie(item, known)) return known
    items.set(item.id, item)
    return item
  }

  function setDraft(id: string, draft: AdminMovieDraft) {
    const item = items.get(id)
    if (!item) return
    if (isAdminMovieDraftDirty(draft)) {
      drafts.set(id, draft)
      validation.set(id, validateAdminMovieDraft(item, draft))
    } else discard(id)
    errors.delete(id)
  }

  function discard(id: string) {
    drafts.delete(id)
    validation.delete(id)
    conflicts.delete(id)
  }

  function stage(
    id: string,
    field: AdminMovieField,
    value: AdminMovieDraftValue,
  ) {
    const item = items.get(id)
    if (item && !pending.has(id))
      setDraft(id, stageAdminMovieOverride(item, drafts.get(id), field, value))
  }

  function restore(id: string, field: AdminMovieField) {
    const item = items.get(id)
    if (item && !pending.has(id))
      setDraft(id, stageAdminMovieRestore(item, drafts.get(id), field))
  }

  function cancel(id: string) {
    if (pending.has(id)) return
    discard(id)
    errors.delete(id)
  }

  function cancelAll() {
    for (const id of dirtyIds.value) cancel(id)
  }

  /** Whether the movie has nothing left to save. */
  async function save(id: string): Promise<boolean> {
    const item = items.get(id)
    const draft = drafts.get(id)
    if (pending.has(id)) return false
    if (!item || !draft) return true
    const firstError = Object.values(validateAdminMovieDraft(item, draft))[0]
    if (firstError) {
      errors.set(id, firstError)
      return false
    }
    const patch = buildAdminMoviePatch(item, draft)
    if (!patch) return true
    pending.add(id)
    errors.delete(id)
    try {
      items.set(id, await api.update(id, patch))
      discard(id)
      return true
    } catch (cause) {
      const error = cause instanceof Error ? cause : new Error(String(cause))
      if (api.isConflict(error)) await rebase(item, draft)
      else errors.set(id, api.errorMessage(error))
      return false
    } finally {
      pending.delete(id)
    }
  }

  /** The typed values stay pending: the next save applies to the new version. */
  async function rebase(before: AdminMovieItem, draft: AdminMovieDraft) {
    const { id } = before
    let fresh: AdminMovieItem | null
    try {
      fresh = await api.find(before)
    } catch {
      errors.set(id, 'Ce film a changé et n’a pas pu être relu. Réessayez.')
      return
    }
    if (!fresh) {
      conflicts.set(id, { found: false, changedFields: [] })
      return
    }
    items.set(id, fresh)
    setDraft(id, rebaseAdminMovieDraft(fresh, draft))
    if (drafts.has(id))
      conflicts.set(id, {
        found: true,
        changedFields: changedAdminMovieFields(before, fresh),
      })
  }

  /** One request per movie, in order; failures stay pending. */
  async function saveAll(): Promise<{ saved: number; failed: string[] }> {
    const ids = dirtyIds.value.filter((id) => !pending.has(id))
    const failed: string[] = []
    if (progress.value) return { saved: 0, failed }
    progress.value = { done: 0, total: ids.length }
    try {
      for (const id of ids) {
        if (!(await save(id))) failed.push(id)
        progress.value = { done: progress.value.done + 1, total: ids.length }
      }
    } finally {
      progress.value = null
    }
    return { saved: ids.length - failed.length, failed }
  }

  return {
    items,
    drafts,
    validation,
    errors,
    conflicts,
    pending,
    progress: readonly(progress),
    dirtyIds,
    remember,
    stage,
    restore,
    cancel,
    cancelAll,
    save,
    saveAll,
  }
}

export type AdminMovieDrafts = ReturnType<typeof useAdminMovieDrafts>
