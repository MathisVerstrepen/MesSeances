<script setup lang="ts">
import { Check, ChevronDown, ChevronUp, Layers3, Search, X } from '@lucide/vue'
import type { AdminLocalMovieGroup, AdminPendingMatch } from '~/types/api'
import type { UnresolvedFilter } from '~/utils/adminTmdbRoute'
import {
  reviewRuntime,
  filterReviewItems,
  nextReviewKey,
  providerLabel,
  reviewSourceKey,
  type CatalogTitle,
  type ReviewListRow,
  type ReviewShortcut,
} from '~/utils/adminTmdbReview'

// Films without identity: compared with TMDB, grouped, or set aside.
const filter = defineModel<UnresolvedFilter>('filter', { required: true })
const review = useAdminTmdbReview()
const { unresolved, nonFilm, selected, queue, locked, detailOpen, sideOpen } =
  review
const wide = useMinWidth(1024)
const threeColumns = useMinWidth(1600)

const search = ref('')
const list = computed(() =>
  filter.value === 'non_film' ? nonFilm : unresolved,
)

function row(match: AdminPendingMatch): ReviewListRow {
  return {
    key: reviewSourceKey(match),
    title: match.source_title,
    meta: `${providerLabel(match.source_provider)} · ${reviewRuntime(match.source_runtime_minutes)}`,
    badge: match.candidates.length ? String(match.candidates.length) : '–',
    poster: match.source_poster_url,
  }
}

const matches = computed(() =>
  filterReviewItems(list.value.items.value, search.value),
)
const withCandidate = computed(() =>
  matches.value.filter((match) => match.candidates.length),
)
const withoutCandidate = computed(() =>
  matches.value.filter((match) => !match.candidates.length),
)
const sections = computed(() => {
  if (filter.value === 'non_film')
    return [{ key: 'non_film', label: '', rows: matches.value.map(row) }]
  const sectioned = filter.value === 'all'
  return [
    {
      key: 'with',
      label: sectioned ? 'Avec candidat' : '',
      rows: filter.value === 'without' ? [] : withCandidate.value.map(row),
    },
    {
      key: 'without',
      label: sectioned ? 'Sans candidat' : '',
      rows: filter.value === 'with' ? [] : withoutCandidate.value.map(row),
    },
  ].filter((section) => section.rows.length)
})
const facets = computed(() => {
  const withCount = unresolved.items.value.filter(
    (match) => match.candidates.length,
  ).length
  const total = unresolved.items.value.length
  return [
    { value: 'all', label: 'Tous', count: total },
    { value: 'with', label: 'Avec', detail: 'candidat', count: withCount },
    { value: 'without', label: 'Sans', count: total - withCount },
    {
      value: 'non_film',
      label: 'Hors films',
      count: nonFilm.items.value.length,
    },
  ] as const
})

const keys = computed(() =>
  sections.value.flatMap((section) => section.rows.map(({ key }) => key)),
)
const byKey = computed(
  () => new Map(matches.value.map((match) => [reviewSourceKey(match), match])),
)
const cursor = useAdminTmdbCursor('unresolved', keys)
const match = computed(() =>
  cursor.current.value === null
    ? null
    : (byKey.value.get(cursor.current.value) ?? null),
)
const upcoming = computed(() => {
  const key =
    cursor.current.value &&
    nextReviewKey(keys.value, cursor.current.value, new Set())
  return key ? (byKey.value.get(key) ?? null) : null
})
const film = useAdminTmdbFilm(match, upcoming)

/** Films the actions apply to: those checked, else the one shown. */
const targets = computed(() => {
  const checked = [...selected.value.values()].filter(
    (item) => item.status !== 'rejected',
  )
  return checked.length ? checked : match.value ? [match.value] : []
})
const checkedCount = computed(() => selected.value.size)
const busy = computed(
  () =>
    locked.value ||
    (!!match.value && queue.jobByKey.value.has(reviewSourceKey(match.value))),
)
const actionsDisabled = computed(() =>
  checkedCount.value ? locked.value || !targets.value.length : busy.value,
)

const menuOpen = ref(false)
const rejecting = ref<readonly AdminPendingMatch[]>([])
const grouping = ref(false)
const question = computed(() => {
  if (rejecting.value.length > 1)
    return `Marquer ${rejecting.value.length} films Non-TMDB ?`
  return rejecting.value[0]
    ? `Marquer « ${rejecting.value[0].source_title} » Non-TMDB ?`
    : ''
})

const draft = useAdminTmdbGroupDraft(() => ({
  key: grouping.value
    ? `${checkedCount.value ? 'selection' : cursor.current.value}`
    : '',
  members: !grouping.value
    ? []
    : checkedCount.value
      ? [...selected.value.values()]
      : match.value
        ? [match.value]
        : [],
  target: null,
}))

const panel = useTemplateRef<{ focus: () => void }>('panel')
const groupPanel = useTemplateRef<{ focus: () => void }>('groupPanel')

/** Leaves the question, menu or group of a film that is no longer shown. */
watch(cursor.current, () => {
  rejecting.value = []
  menuOpen.value = false
  if (!checkedCount.value) grouping.value = false
})
watch(checkedCount, () => {
  rejecting.value = []
})

function open(key: string) {
  cursor.current.value = key
  sideOpen.value = false
  detailOpen.value = true
}

/** After a decision on the film shown; one on checked films leaves it there. */
function afterDecision(decided: readonly AdminPendingMatch[]) {
  const shown = match.value && reviewSourceKey(match.value)
  if (decided.some((item) => reviewSourceKey(item) === shown)) cursor.advance()
  else cursor.hold()
}

function associate(id = film.selected.value?.id) {
  if (!match.value || id === undefined || busy.value || cursor.settling())
    return
  if (review.associate(match.value, id)) cursor.advance()
}

function askReject() {
  if (actionsDisabled.value || cursor.settling()) return
  rejecting.value = targets.value
}

function reject() {
  const decided = rejecting.value.filter((item) => review.reject(item))
  rejecting.value = []
  if (decided.length) {
    review.clearSelected()
    afterDecision(decided)
  }
}

function classify(token: string) {
  if (actionsDisabled.value) return
  const decided = targets.value
  if (review.classify(decided, token)) {
    review.clearSelected()
    afterDecision(decided)
  }
}

function joinGroup(
  group: AdminLocalMovieGroup,
  films: readonly AdminPendingMatch[],
) {
  if (locked.value || cursor.settling() || !films.length) return
  if (!review.addToGroup(group, films)) return
  grouping.value = false
  afterDecision(films)
}

function createGroup() {
  const primary = draft.primary.value
  const films = draft.included.value
  if (locked.value || cursor.settling() || !primary || films.length < 2) return
  if (!review.createGroup(films, primary)) return
  grouping.value = false
  afterDecision(films)
}

// Stacked on a narrow screen, the other table must not open under its footer.
watch(grouping, async () => {
  await nextTick()
  if (!wide.value) window.scrollTo({ top: 0 })
})

function toggleGrouping() {
  if (!match.value && !checkedCount.value) return
  grouping.value = !grouping.value
}

async function openSide() {
  showSidePanel(sideOpen)
  await nextTick()
  if (grouping.value) groupPanel.value?.focus()
  else panel.value?.focus()
}

function compareTitle(item: CatalogTitle) {
  film.compare({
    id: item.id,
    title: item.title,
    poster_url: item.poster ?? undefined,
    detail_url: item.detailUrl,
  })
  if (!threeColumns.value) sideOpen.value = false
}

useAdminTmdbShortcuts((shortcut: ReviewShortcut) => {
  switch (shortcut.type) {
    case 'previous':
      return cursor.move(-1)
    case 'next':
      return cursor.move(1)
    case 'candidate': {
      const column = film.columns.value[shortcut.index]
      if (!column || grouping.value) return false
      return film.select(column.id)
    }
    case 'confirm':
      if (rejecting.value.length) return reject()
      if (grouping.value) return createGroup()
      // With films checked, Enter is not about the one that happens to show.
      return checkedCount.value ? false : associate()
    case 'non-film':
      if (actionsDisabled.value || rejecting.value.length) return false
      menuOpen.value = true
      return
    case 'reject':
      return askReject()
    case 'group':
      return toggleGrouping()
    case 'search':
      return void openSide()
    case 'escape':
      if (rejecting.value.length) rejecting.value = []
      else if (sideOpen.value) sideOpen.value = false
      else if (leaveSearchField()) return
      else if (grouping.value) grouping.value = false
      else return false
  }
})
</script>

<template>
  <AdminTmdbWorkspace side-label="Autres pistes">
    <template #list>
      <AdminTmdbList
        v-model:search="search"
        :sections="sections"
        :current="cursor.current.value"
        search-label="Filtrer par titre ou source"
        :loading="!list.loaded.value"
        :error="list.error.value"
        :empty-text="search ? 'Aucun film trouvé' : 'Aucun film à identifier'"
        checkable
        :checked="new Set(selected.keys())"
        @open="open"
        @toggle="review.toggleSelected(byKey.get($event)!)"
        @clear="review.clearSelected()"
        @retry="list.refresh()"
      >
        <template #filters>
          <AdminTmdbFacets
            v-model="filter"
            label="Films affichés"
            :options="facets"
          />
        </template>
      </AdminTmdbList>
    </template>

    <template v-if="match || grouping">
      <AdminTmdbDetailBar
        :position="cursor.position.value"
        :total="keys.length"
        @back="detailOpen = false"
        @move="cursor.move"
      />
      <AdminTmdbGroupComposer
        v-if="grouping"
        :draft="draft"
        :disabled="locked"
      />
      <template v-else-if="match">
        <AdminTmdbFilmHeader :match="match" />
        <AdminTmdbComparison
          :key="reviewSourceKey(match)"
          :match="match"
          :columns="film.columns.value"
          :selected-id="film.selected.value?.id ?? null"
          :wide="wide"
          :disabled="busy"
          @select="film.select"
          @confirm="associate"
          @reload="film.loadDetails([$event])"
        >
          <p
            v-if="!film.columns.value.length"
            class="px-3 py-5 text-sm text-muted lg:px-5"
            role="status"
          >
            {{
              film.film.value?.state === 'ready'
                ? 'Aucun film TMDB trouvé'
                : film.film.value?.state === 'error'
                  ? film.film.value.error
                  : 'Recherche sur TMDB…'
            }}
          </p>
        </AdminTmdbComparison>
      </template>

      <AdminTmdbActionBar
        :question="question"
        danger
        @confirm="reject"
        @cancel="rejecting = []"
      >
        <template v-if="grouping">
          <button
            type="button"
            class="editorial-button max-lg:col-span-2"
            :disabled="locked || draft.included.value.length < 2"
            @click="createGroup"
          >
            <Layers3 :size="16" aria-hidden="true" />
            Créer le regroupement ({{ draft.included.value.length }})
            <AdminTmdbKey label="↵" />
          </button>
          <button
            type="button"
            class="editorial-button-outline min-[100rem]:hidden"
            @click="openSide"
          >
            <Search :size="16" aria-hidden="true" />
            Autres pistes
            <AdminTmdbKey label="/" />
          </button>
          <button
            type="button"
            class="editorial-button-outline lg:ml-auto"
            @click="grouping = false"
          >
            Annuler
            <AdminTmdbKey label="Échap" />
          </button>
        </template>
        <template v-else>
          <button
            v-if="!wide"
            type="button"
            class="editorial-button col-span-2 min-w-0"
            :disabled="busy || !film.selected.value"
            @click="associate()"
          >
            <Check :size="16" class="shrink-0" aria-hidden="true" />
            <span class="truncate"
              >Associer<template v-if="film.selected.value">
                · {{ film.selected.value.title
                }}<template v-if="film.selected.value.year">
                  ({{ film.selected.value.year }})</template
                ></template
              ></span
            >
          </button>
          <AdminTmdbNonFilmMenu
            v-model:open="menuOpen"
            :disabled="
              actionsDisabled || !targets.some((target) => target.movie_id)
            "
            :count="checkedCount ? targets.length : undefined"
            @choose="classify"
          />
          <button
            type="button"
            class="editorial-button-danger whitespace-nowrap max-lg:px-2 lg:px-3.5"
            :disabled="actionsDisabled"
            @click="askReject"
          >
            <X :size="14" aria-hidden="true" />
            <span
              >Aucun résultat<span class="max-lg:sr-only"> TMDB</span
              ><template v-if="checkedCount">
                ({{ targets.length }})</template
              ></span
            >
            <AdminTmdbKey label="N" />
          </button>
          <button
            type="button"
            class="editorial-button-outline whitespace-nowrap min-[100rem]:hidden max-lg:order-1 max-lg:px-2 lg:order-2 lg:ml-auto"
            @click="openSide"
          >
            <Search :size="16" aria-hidden="true" />
            Autres pistes
            <AdminTmdbKey label="/" />
          </button>
          <button
            type="button"
            class="editorial-button-outline whitespace-nowrap max-lg:order-2 max-lg:px-2 lg:order-1 lg:px-3.5"
            :disabled="locked"
            @click="toggleGrouping"
          >
            <Layers3 :size="16" aria-hidden="true" />
            Regrouper<template v-if="checkedCount">
              ({{ checkedCount }})</template
            >
            <AdminTmdbKey label="G" />
          </button>
        </template>
        <template v-if="wide && !grouping">
          <button
            type="button"
            class="editorial-button-outline order-3 px-3 min-[100rem]:ml-auto"
            aria-label="Film précédent"
            :disabled="cursor.position.value <= 0"
            @click="cursor.move(-1)"
          >
            <AdminTmdbKey label="↑" />
          </button>
          <button
            type="button"
            class="editorial-button-outline order-3 px-3.5"
            :disabled="cursor.position.value >= keys.length - 1"
            @click="cursor.move(1)"
          >
            Passer
            <AdminTmdbKey label="↓" />
          </button>
        </template>
      </AdminTmdbActionBar>
    </template>
    <AdminTmdbEmpty
      v-else-if="list.loaded.value"
      text="Aucun film à comparer"
    />

    <template #side>
      <AdminTmdbGroupSide
        v-if="grouping"
        ref="groupPanel"
        :draft="draft"
        :disabled="locked"
        @add="draft.add"
        @join="joinGroup($event, draft.included.value)"
      />
      <template v-else-if="match">
        <AdminTmdbCatalogTitles
          :films="film.film.value?.catalog ?? []"
          @compare="compareTitle"
        />
        <AdminTmdbSearchPanel
          ref="panel"
          :film="film"
          :title="match.source_title"
          :by-words="!match.candidates.length"
          @compare="film.compare"
        />
        <AdminTmdbNearGroups
          :match="match"
          :disabled="busy"
          @join="joinGroup($event, [match])"
        />
      </template>
    </template>
  </AdminTmdbWorkspace>
</template>
