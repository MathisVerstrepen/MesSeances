<script setup lang="ts">
import { Layers3, Search } from '@lucide/vue'
import type { AdminLocalMovieGroup, AdminPendingMatch } from '~/types/api'
import {
  DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD,
  findMissedLocalGroupings,
  MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES,
  MISSED_LOCAL_GROUPING_THRESHOLDS,
  type MissedLocalGrouping,
} from '~/utils/adminLocalMovieGroups'
import {
  reviewRuntime,
  countLabel,
  filterReviewItems,
  percent,
  providerLabel,
  reviewSourceKey,
  type ReviewListRow,
  type ReviewShortcut,
} from '~/utils/adminTmdbReview'

// Films TMDB does not know: put together when cinemas show the same one.
const review = useAdminTmdbReview()
const {
  rejected,
  nonFilm,
  groups,
  selected,
  queue,
  locked,
  detailOpen,
  sideOpen,
} = review
const wide = useMinWidth(1024)

const search = ref('')
const filter = ref<'all' | 'near'>('all')
const threshold = ref<number>(DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD)

const matches = computed(() =>
  filterReviewItems(rejected.items.value, search.value),
)
/** Talks and shows still to decide may belong with a « Non-TMDB » film. */
const suggestions = computed(() => {
  const waiting = queue.jobByKey.value
  return findMissedLocalGroupings(
    [...rejected.items.value, ...nonFilm.items.value].filter(
      (match) => !waiting.has(reviewSourceKey(match)),
    ),
    groups.items.value,
    threshold.value,
  )
})
const shownSuggestions = computed(() => {
  const shown = new Set(
    filterReviewItems(
      suggestions.value.flatMap((suggestion) =>
        suggestion.members.map((member) => member.source),
      ),
      search.value,
    ).map(reviewSourceKey),
  )
  return suggestions.value.filter((suggestion) =>
    suggestion.members.some((member) =>
      shown.has(reviewSourceKey(member.source)),
    ),
  )
})

function filmRow(match: AdminPendingMatch): ReviewListRow {
  return {
    key: reviewSourceKey(match),
    title: match.source_title,
    meta: `${providerLabel(match.source_provider)} · ${reviewRuntime(match.source_runtime_minutes)}`,
    badge: '',
    poster: match.source_poster_url,
  }
}

function suggestionRow(
  suggestion: MissedLocalGrouping<AdminPendingMatch>,
): ReviewListRow {
  const count = suggestion.members.length
  return {
    key: suggestion.key,
    title: suggestion.members[0]!.source.source_title,
    meta: suggestion.group
      ? `Ajouter ${count} à ${suggestion.group.local_movie_id}`
      : `Nouveau · ${countLabel(count, 'film')}`,
    alert:
      suggestion.runtimeGap !== null &&
      suggestion.runtimeGap >= MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES
        ? `écart ${suggestion.runtimeGap} min`
        : undefined,
    badge: percent(suggestion.score),
  }
}

const near = computed(() => filter.value === 'near')
const sections = computed(() => [
  {
    key: filter.value,
    label: '',
    rows: near.value
      ? shownSuggestions.value.map(suggestionRow)
      : matches.value.map(filmRow),
  },
])
const facets = computed(
  () =>
    [
      { value: 'all', label: 'Tous', count: rejected.items.value.length },
      { value: 'near', label: 'À regrouper', count: suggestions.value.length },
    ] as const,
)
const keys = computed(() => sections.value[0]!.rows.map(({ key }) => key))
const cursor = useAdminTmdbCursor('rejected', keys)
const match = computed(
  () =>
    matches.value.find(
      (item) => reviewSourceKey(item) === cursor.current.value,
    ) ?? null,
)
const suggestion = computed(
  () =>
    shownSuggestions.value.find((item) => item.key === cursor.current.value) ??
    null,
)

const draft = useAdminTmdbGroupDraft(() => {
  if (near.value)
    return {
      key: suggestion.value?.key ?? '',
      members: suggestion.value?.members.map((member) => member.source) ?? [],
      target: suggestion.value?.group ?? null,
    }
  if (selected.value.size)
    return {
      key: 'selection',
      members: [...selected.value.values()],
      target: null,
    }
  return {
    key: cursor.current.value ?? '',
    members: match.value ? [match.value] : [],
    target: null,
  }
})
const { included, members, target } = draft

const menuOpen = ref(false)
const failedJob = computed(() => {
  const job =
    match.value && queue.jobByKey.value.get(reviewSourceKey(match.value))
  return !near.value && job?.state === 'failed' ? job : null
})
const disabled = computed(
  () =>
    locked.value ||
    included.value.some((item) =>
      queue.jobByKey.value.has(reviewSourceKey(item)),
    ),
)

function open(key: string) {
  cursor.current.value = key
  sideOpen.value = false
  detailOpen.value = true
}

function afterDecision() {
  review.clearSelected()
  // A suggestion leaves the list by itself, a film only once it is sent.
  if (near.value) cursor.hold()
  else cursor.advance()
  if (!keys.value.length) detailOpen.value = false
}

function create() {
  if (disabled.value || cursor.settling()) return
  if (included.value.length < 2 || !draft.primary.value) return
  if (review.createGroup(included.value, draft.primary.value)) afterDecision()
}

function join(group: AdminLocalMovieGroup) {
  if (disabled.value || cursor.settling() || !included.value.length) return
  if (review.addToGroup(group, included.value)) afterDecision()
}

function classify(token: string) {
  if (disabled.value) return
  if (review.classify(included.value, token)) afterDecision()
}

const side = useTemplateRef<{ focus: () => void }>('side')

async function openSide() {
  showSidePanel(sideOpen)
  await nextTick()
  side.value?.focus()
}

watch(cursor.current, () => {
  menuOpen.value = false
})

useAdminTmdbShortcuts((shortcut: ReviewShortcut) => {
  switch (shortcut.type) {
    case 'previous':
      return cursor.move(-1)
    case 'next':
      return cursor.move(1)
    case 'confirm':
    case 'group':
      return target.value ? join(target.value) : create()
    case 'non-film':
      if (disabled.value || !included.value.length) return false
      menuOpen.value = true
      return
    case 'search':
      return void openSide()
    case 'escape':
      if (sideOpen.value) sideOpen.value = false
      else if (leaveSearchField()) return
      else if (selected.value.size && !near.value) review.clearSelected()
      else return false
      return
    default:
      return false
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
        :loading="!rejected.loaded.value || (near && !groups.loaded.value)"
        :error="rejected.error.value || (near ? groups.error.value : '')"
        :empty-text="near ? 'Aucun film à regrouper' : search ? 'Aucun film trouvé' : 'Aucun film Non-TMDB'"
        :checkable="!near"
        :posters="!near"
        :checked="near ? undefined : new Set(selected.keys())"
        @open="open"
        @toggle="review.toggleSelected(matches.find((item) => reviewSourceKey(item) === $event)!)"
        @clear="review.clearSelected()"
        @retry="review.refreshAll()"
      >
        <template #filters>
          <AdminTmdbFacets
            v-model="filter"
            label="Films affichés"
            :options="facets"
          >
            <label
              class="flex flex-auto items-center border-l-2 border-ink pl-2 whitespace-nowrap"
            >
              <span class="max-[99.99rem]:sr-only">Similarité</span>
              <select
                v-model.number="threshold"
                class="min-h-10 min-w-0 flex-1 cursor-pointer bg-transparent px-1 focus-visible:ring-inset focus-visible:ring-offset-0 lg:min-h-[30px]"
              >
                <option
                  v-for="value in MISSED_LOCAL_GROUPING_THRESHOLDS"
                  :key="value"
                  :value="value"
                >
                  ≥ {{ percent(value) }}
                </option>
              </select>
            </label>
          </AdminTmdbFacets>
        </template>
      </AdminTmdbList>
    </template>

    <template v-if="members.length">
      <AdminTmdbDetailBar
        :position="cursor.position.value"
        :total="keys.length"
        @back="detailOpen = false"
        @move="cursor.move"
      />
      <AdminTmdbFailure v-if="failedJob" :job="failedJob" />
      <AdminTmdbGroupComposer :draft="draft" :disabled="disabled" />
      <AdminTmdbActionBar question="">
        <button
          v-if="target"
          type="button"
          class="editorial-button max-lg:col-span-2"
          :disabled="disabled || !included.length"
          @click="join(target)"
        >
          <Layers3 :size="16" aria-hidden="true" />
          Ajouter à {{ target.local_movie_id }} ({{ included.length }})
          <AdminTmdbKey label="↵" />
        </button>
        <button
          v-if="!target || members.length > 1"
          type="button"
          class="max-lg:col-span-2"
          :class="target ? 'editorial-button-outline' : 'editorial-button'"
          :disabled="disabled || included.length < 2"
          @click="create"
        >
          <Layers3 :size="16" aria-hidden="true" />
          Créer {{ target ? 'un nouveau' : 'le' }} regroupement ({{
            included.length
          }})
          <AdminTmdbKey v-if="!target" label="↵" />
        </button>
        <AdminTmdbNonFilmMenu
          v-model:open="menuOpen"
          :disabled="disabled || !included.some((item) => item.movie_id)"
          :count="included.length > 1 ? included.length : undefined"
          @choose="classify"
        />
        <button
          type="button"
          class="editorial-button-outline whitespace-nowrap max-lg:px-2 min-[100rem]:hidden"
          @click="openSide"
        >
          <Search :size="16" aria-hidden="true" />
          Autres pistes
          <AdminTmdbKey label="/" />
        </button>
        <template v-if="wide">
          <button
            type="button"
            class="editorial-button-outline ml-auto px-3"
            aria-label="Précédent"
            :disabled="cursor.position.value <= 0"
            @click="cursor.move(-1)"
          >
            <AdminTmdbKey label="↑" />
          </button>
          <button
            type="button"
            class="editorial-button-outline px-3.5"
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
      v-else-if="rejected.loaded.value"
      text="Aucun film à comparer"
    />

    <template #side>
      <AdminTmdbGroupSide
        v-if="members.length"
        ref="side"
        :draft="draft"
        :disabled="disabled"
        @add="draft.add"
        @join="join"
      />
    </template>
  </AdminTmdbWorkspace>
</template>
