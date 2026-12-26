import type {
  AdminTheaterLocationCandidate,
  AdminTheaterPosition,
} from '~/types/api'
import { readLocationInput } from '~/utils/adminTheaterLocationPoint'
import {
  chosenPoint,
  LOCATION_CANDIDATE_COUNT,
  proposedChoice,
  storedCandidates,
  type AdminLocationChoice,
} from '~/utils/adminTheaterLocations'
import type { GeographicPoint } from '~/utils/theaterDistance'

type Api = Pick<
  ReturnType<typeof useMesSeancesApi>,
  | 'adminTheaterLocationCandidates'
  | 'adminSetManualTheaterLocation'
  | 'adminVerifyTheaterLocation'
>

/** Browsing the list with the arrows does not search every cinema. */
const SEARCH_DELAY = 180

interface Search {
  /** The address searched: a new one is searched again. */
  address: string
  candidates: AdminTheaterLocationCandidate[]
}

const addressOf = (item: AdminTheaterPosition) =>
  [item.address, item.postal_code, item.city].join('|')

/** The open cinema: its IGN candidates and the point chosen for it. */
export function useAdminTheaterPosition(
  api: Api,
  item: Readonly<Ref<AdminTheaterPosition | null>>,
) {
  const candidates = shallowRef<AdminTheaterLocationCandidate[]>([])
  const searching = ref(false)
  const searchError = ref('')
  const choice = ref<AdminLocationChoice>({ kind: 'none' })
  const input = ref('')
  const inputError = ref('')
  const inputPending = ref(false)
  /** Addresses found for the text typed in the field. */
  const results = shallowRef<AdminTheaterLocationCandidate[] | null>(null)
  const saving = ref(false)
  const saveError = ref('')

  const searches = new Map<string, Search>()
  /** Points chosen by hand and not saved, by cinema. */
  const drafts = reactive(new Map<string, AdminLocationChoice>())
  /** A person chose a point: the search no longer proposes one. */
  let chosen = false
  let requestId = 0
  let inputId = 0
  let searchTimer: ReturnType<typeof setTimeout> | undefined

  const point = computed(() =>
    item.value ? chosenPoint(item.value, candidates.value, choice.value) : null,
  )

  function show(found: AdminTheaterLocationCandidate[]) {
    const current = item.value
    candidates.value = found.slice(0, LOCATION_CANDIDATE_COUNT)
    if (!current) return
    const draft = drafts.get(current.theater_id)
    choice.value = draft ?? proposedChoice(current, candidates.value)
  }

  async function search(current: AdminTheaterPosition) {
    const id = ++requestId
    const address = addressOf(current)
    searching.value = true
    searchError.value = ''
    try {
      const response = await api.adminTheaterLocationCandidates(
        current.provider,
        current.provider_theater_id,
      )
      searches.set(current.theater_id, {
        address,
        candidates: response.candidates,
      })
      if (id !== requestId) return
      if (!chosen) show(response.candidates)
      else
        candidates.value = response.candidates.slice(
          0,
          LOCATION_CANDIDATE_COUNT,
        )
    } catch (cause) {
      if (id !== requestId) return
      searchError.value = getFrenchAdminApiError(cause)
      if (!chosen) show(storedCandidates(current))
    } finally {
      if (id === requestId) searching.value = false
    }
  }

  function retrySearch() {
    if (item.value) void search(item.value)
  }

  function clearInput() {
    inputId += 1
    input.value = ''
    inputError.value = ''
    inputPending.value = false
    results.value = null
  }

  watch(
    () => item.value && `${item.value.theater_id}|${addressOf(item.value)}`,
    () => {
      const current = item.value
      clearTimeout(searchTimer)
      requestId += 1
      chosen = false
      searching.value = false
      searchError.value = ''
      saveError.value = ''
      clearInput()
      if (!current) {
        candidates.value = []
        choice.value = { kind: 'none' }
        return
      }
      const known = searches.get(current.theater_id)
      if (known?.address === addressOf(current)) return show(known.candidates)
      show([])
      searching.value = true
      searchTimer = setTimeout(() => void search(current), SEARCH_DELAY)
    },
    { immediate: true },
  )

  function choose(next: AdminLocationChoice) {
    const current = item.value
    if (!current || saving.value) return
    chosen = true
    choice.value = next
    saveError.value = ''
    if (next.kind === 'point') drafts.set(current.theater_id, next)
    else drafts.delete(current.theater_id)
  }

  function chooseCandidate(index: number) {
    if (candidates.value[index]) choose({ kind: 'candidate', index })
  }

  function choosePoint(position: GeographicPoint) {
    clearInput()
    choose({ kind: 'point', point: position, origin: 'point', label: '' })
  }

  /** Forgets what was chosen; false when there was nothing to forget. */
  function cancelChoice(): boolean {
    const current = item.value
    if (!current || saving.value) return false
    if (results.value || inputError.value || input.value) {
      clearInput()
      return true
    }
    const proposed = proposedChoice(current, candidates.value)
    if (JSON.stringify(choice.value) === JSON.stringify(proposed)) return false
    choose(proposed)
    chosen = false
    return true
  }

  async function submitInput() {
    const current = item.value
    if (!current) return
    const read = readLocationInput(input.value)
    const id = ++inputId
    inputError.value = ''
    results.value = null
    inputPending.value = false
    if (read.kind === 'empty') return
    if (read.kind === 'error') {
      inputError.value = read.message
      return
    }
    if (read.kind === 'point') return choosePoint(read.point)
    inputPending.value = true
    try {
      const response = await api.adminTheaterLocationCandidates(
        current.provider,
        current.provider_theater_id,
        read.text,
      )
      if (id !== inputId) return
      results.value = response.candidates
      if (!response.candidates.length)
        inputError.value = 'Aucune adresse trouvée.'
    } catch (cause) {
      if (id === inputId) inputError.value = getFrenchAdminApiError(cause)
    } finally {
      if (id === inputId) inputPending.value = false
    }
  }

  function chooseResult(result: AdminTheaterLocationCandidate) {
    clearInput()
    choose({
      kind: 'point',
      point: { latitude: result.latitude, longitude: result.longitude },
      origin: 'ign',
      label: result.label,
    })
  }

  /**
   * Saves the chosen point, or confirms the stored one. Returns the fields that
   * changed, or null after a refusal; the choice is kept in that case.
   */
  async function save(
    confirmCurrent: boolean,
  ): Promise<
    { id: string; change: Partial<AdminTheaterPosition> } | 'conflict' | null
  > {
    const current = item.value
    const target = confirmCurrent ? null : point.value
    if (!current || saving.value || (!confirmCurrent && !target)) return null
    const selected = choice.value
    saving.value = true
    saveError.value = ''
    try {
      const { provider, provider_theater_id: id, updated_at } = current
      const settled = { published: true, issue: undefined, check: undefined }
      if (!target) {
        if (!updated_at) return null
        const response = await api.adminVerifyTheaterLocation(provider, id, {
          expected_updated_at: updated_at,
        })
        drafts.delete(current.theater_id)
        return {
          id: current.theater_id,
          change: {
            ...settled,
            ...response,
            // A match confirmed at another address becomes a manual position.
            status: current.issue ? 'manual' : current.status,
          },
        }
      }
      const origin = selected.kind === 'point' ? selected.origin : 'ign'
      const response = await api.adminSetManualTheaterLocation(provider, id, {
        expected_updated_at: updated_at,
        ...target,
        origin,
      })
      drafts.delete(current.theater_id)
      return {
        id: current.theater_id,
        change: {
          ...settled,
          ...target,
          origin,
          status: 'manual',
          updated_at: response.updated_at,
          verified_at: response.updated_at,
          suggestion: null,
          can_accept_suggestion: false,
          label: undefined,
          score: undefined,
        },
      }
    } catch (cause) {
      const conflict = getApiErrorStatus(cause) === 409
      saveError.value = conflict
        ? 'La position a changé entre-temps. Votre point est conservé : vérifiez, puis enregistrez.'
        : getFrenchAdminApiError(cause)
      return conflict ? 'conflict' : null
    } finally {
      saving.value = false
    }
  }

  /** After a save, the stored point is the choice. */
  function settle() {
    if (item.value) choice.value = { kind: 'current' }
  }

  function dispose() {
    clearTimeout(searchTimer)
    requestId += 1
    inputId += 1
  }

  return {
    candidates,
    searching,
    searchError,
    choice,
    point,
    input,
    inputError,
    inputPending,
    results,
    saving,
    saveError,
    drafts,
    retrySearch,
    choose,
    chooseCandidate,
    choosePoint,
    chooseResult,
    cancelChoice,
    clearInput,
    submitInput,
    save,
    settle,
    dispose,
  }
}
