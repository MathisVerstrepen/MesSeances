<script setup lang="ts">
import { GitMerge, Search } from '@lucide/vue'
import type { AdminLocalMovieGroup } from '~/types/api'
import {
  DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD,
  findMissedLocalGroupMerges,
  localMovieGroupTitle,
  MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES,
  MISSED_LOCAL_GROUPING_THRESHOLDS,
  type MissedLocalGroupMerge,
} from '~/utils/adminLocalMovieGroups'
import {
  reviewRuntime,
  countLabel,
  filterGroups,
  groupMergeSummary,
  percent,
  providerLabel,
  sortGroups,
  type ReviewListRow,
  type ReviewShortcut,
} from '~/utils/adminTmdbReview'

// Local films: their sources, and those that should be a single one.
const review = useAdminTmdbReview()
const { groups, selectedGroupIds, queue, locked, detailOpen, sideOpen } = review

const search = ref('')
const filter = ref<'all' | 'active' | 'empty'>('all')
const threshold = ref<number>(DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD)

const isActive = (group: AdminLocalMovieGroup) =>
  group.members.some((member) => member.available)
const sorted = computed(() => sortGroups(groups.items.value))
const facets = computed(() => {
  const total = sorted.value.length
  const active = sorted.value.filter(isActive).length
  return [
    { value: 'all', label: 'Tous', count: total },
    { value: 'active', label: 'Actifs', count: active },
    { value: 'empty', label: 'Sans source', count: total - active },
  ] as const
})
const shown = computed(() =>
  filterGroups(sorted.value, search.value).filter(
    (group) =>
      filter.value === 'all' || isActive(group) === (filter.value === 'active'),
  ),
)

function row(group: AdminLocalMovieGroup): ReviewListRow {
  return {
    key: reviewGroupKey(group.local_movie_id),
    title: localMovieGroupTitle(group),
    meta: `${group.local_movie_id} · ${providerLabel(group.primary.source_provider)}`,
    badge: `${group.members.filter((member) => member.available).length}/${group.members.length}`,
  }
}

const sections = computed(() => [
  { key: 'groups', label: '', rows: shown.value.map(row) },
])
const keys = computed(() => sections.value[0]!.rows.map(({ key }) => key))
const byKey = computed(
  () =>
    new Map(
      groups.items.value.map((group) => [
        reviewGroupKey(group.local_movie_id),
        group,
      ]),
    ),
)
const cursor = useAdminTmdbCursor('groups', keys)

const checkedKeys = computed(
  () => new Set([...selectedGroupIds.value].map(reviewGroupKey)),
)
/** Groups side by side: those checked, else the one shown. */
const opened = computed(() => {
  const checked = [...checkedKeys.value].flatMap(
    (key) => byKey.value.get(key) ?? [],
  )
  if (checked.length) return checked
  const current = cursor.current.value && byKey.value.get(cursor.current.value)
  return current ? [current] : []
})
const merging = computed(() => opened.value.length > 1)
const keptId = ref('')
/** Kept group: the one chosen, else the oldest, the likeliest already shared. */
const kept = computed(
  () =>
    opened.value.find((group) => group.local_movie_id === keptId.value) ??
    oldestGroup(opened.value),
)
const summary = computed(() => groupMergeSummary(opened.value))

const suggestions = computed(() =>
  findMissedLocalGroupMerges(
    groups.items.value.filter(
      (group) =>
        !queue.jobByKey.value.has(reviewGroupKey(group.local_movie_id)),
    ),
    threshold.value,
  ),
)

function oldestGroup(
  items: readonly AdminLocalMovieGroup[],
): AdminLocalMovieGroup | undefined {
  const number = (group: AdminLocalMovieGroup) =>
    Number(group.local_movie_id.replace(/\D+/g, '')) || Number.MAX_SAFE_INTEGER
  return [...items].sort((left, right) => number(left) - number(right))[0]
}

function isOpened(suggestion: MissedLocalGroupMerge): boolean {
  return (
    suggestion.groups.length === selectedGroupIds.value.size &&
    suggestion.groups.every(({ group }) =>
      selectedGroupIds.value.has(group.local_movie_id),
    )
  )
}

function open(key: string) {
  // A group opened by itself replaces the comparison under way.
  if (!checkedKeys.value.has(key)) clear()
  cursor.current.value = key
  sideOpen.value = false
  detailOpen.value = true
}

function toggle(key: string) {
  const id = byKey.value.get(key)?.local_movie_id
  if (!id) return
  const next = new Set(selectedGroupIds.value)
  if (!next.delete(id)) next.add(id)
  selectedGroupIds.value = next
}

function clear() {
  selectedGroupIds.value = new Set()
  keptId.value = ''
}

function compare(suggestion: MissedLocalGroupMerge) {
  selectedGroupIds.value = new Set(
    suggestion.groups.map(({ group }) => group.local_movie_id),
  )
  keptId.value = suggestion.suggestedTarget.local_movie_id
  cursor.current.value = reviewGroupKey(keptId.value)
  // Enter is now for the merge, no longer for the suggestion.
  if (document.activeElement instanceof HTMLElement)
    document.activeElement.blur()
  cursor.hold()
  sideOpen.value = false
  detailOpen.value = true
}

const disabled = computed(
  () =>
    locked.value ||
    opened.value.some((group) =>
      queue.jobByKey.value.has(reviewGroupKey(group.local_movie_id)),
    ),
)
const confirmingMerge = ref(false)
const unmergingId = ref('')
const question = computed(() =>
  confirmingMerge.value && kept.value
    ? `Fusionner ${opened.value.length} regroupements dans ${kept.value.local_movie_id} ?`
    : '',
)
watch([cursor.current, selectedGroupIds], () => {
  confirmingMerge.value = false
  unmergingId.value = ''
})

function askMerge() {
  if (merging.value && !disabled.value && !cursor.settling())
    confirmingMerge.value = true
}

function merge() {
  const target = kept.value
  if (!target || !merging.value || disabled.value) return
  confirmingMerge.value = false
  const others = opened.value.filter((group) => group !== target)
  if (!review.mergeGroups(target, others)) return
  clear()
  cursor.hold()
}

function unmerge(group: AdminLocalMovieGroup) {
  unmergingId.value = ''
  if (disabled.value || !review.unmerge(group)) return
  if (merging.value) cursor.hold()
  else cursor.advance()
}

const radioName = useId()
const title = computed(() =>
  merging.value
    ? `Fusion de ${opened.value.length} regroupements`
    : opened.value[0]
      ? localMovieGroupTitle(opened.value[0])
      : '',
)

function openSide() {
  showSidePanel(sideOpen)
}

useAdminTmdbShortcuts((shortcut: ReviewShortcut) => {
  switch (shortcut.type) {
    case 'previous':
      return cursor.move(-1)
    case 'next':
      return cursor.move(1)
    case 'confirm':
      if (confirmingMerge.value) return merge()
      return merging.value ? askMerge() : false
    case 'group':
      return merging.value ? askMerge() : false
    case 'search':
      return openSide()
    case 'escape':
      if (confirmingMerge.value) confirmingMerge.value = false
      else if (unmergingId.value) unmergingId.value = ''
      else if (sideOpen.value) sideOpen.value = false
      else if (leaveSearchField()) return
      else if (selectedGroupIds.value.size) clear()
      else return false
      return
    default:
      return false
  }
})
</script>

<template>
  <AdminTmdbWorkspace side-label="Fusions possibles">
    <template #list>
      <AdminTmdbList
        v-model:search="search"
        :sections="sections"
        :current="cursor.current.value"
        search-label="Filtrer par titre ou identifiant"
        :loading="!groups.loaded.value"
        :error="groups.error.value"
        :empty-text="search ? 'Aucun regroupement trouvé' : 'Aucun regroupement'"
        checkable
        :posters="false"
        :checked="checkedKeys"
        @open="open"
        @toggle="toggle"
        @clear="clear"
        @retry="groups.refresh()"
      >
        <template #filters>
          <AdminTmdbFacets
            v-model="filter"
            label="Regroupements affichés"
            :options="facets"
          />
        </template>
      </AdminTmdbList>
    </template>

    <template v-if="opened.length">
      <AdminTmdbDetailBar
        :position="cursor.position.value"
        :total="keys.length"
        @back="detailOpen = false"
        @move="cursor.move"
      />
      <header
        class="flex items-start justify-between gap-4 px-3 py-3 lg:px-4 lg:pb-2.5 min-[100rem]:px-5"
      >
        <div class="min-w-0">
          <h2
            class="editorial-heading [overflow-wrap:anywhere] tracking-[-0.05em] lg:text-2xl lg:leading-[1.05] min-[100rem]:text-[28px]"
          >
            {{ title }}
          </h2>
          <p class="mt-1.5 flex flex-wrap gap-x-3.5 gap-y-1 text-[13px]">
            <strong>{{ countLabel(summary.films, 'film') }}</strong>
            <span v-if="summary.runtime"
              >{{ merging ? 'Durées identiques' : 'Durée' }}
              :
              {{ reviewRuntime(summary.runtime) }}</span
            >
            <strong
              v-else-if="summary.spread"
              :class="
                summary.spread >= MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES
                  ? 'text-primary'
                  : ''
              "
              >Écart de durée : {{ summary.spread }} min</strong
            >
          </p>
        </div>
        <span
          v-if="merging && summary.similarity !== null"
          class="shrink-0 border-2 border-ink bg-highlight px-1.5 font-mono text-[11.5px] font-bold whitespace-nowrap"
          >Similarité {{ percent(summary.similarity) }}</span
        >
      </header>
      <div
        class="grid min-h-0 flex-1 content-start gap-4 px-3 pt-1 pb-5 lg:overflow-y-auto lg:overscroll-contain lg:px-4 min-[100rem]:px-5"
        :class="merging ? 'xl:grid-cols-2' : 'max-w-3xl'"
      >
        <AdminTmdbGroupCard
          v-for="group in opened"
          :key="group.local_movie_id"
          :group="group"
          :kept="merging ? group === kept : undefined"
          :radio-name="radioName"
          :disabled="disabled"
          :confirming="unmergingId === group.local_movie_id"
          @keep="keptId = group.local_movie_id"
          @ask="unmergingId = group.local_movie_id"
          @cancel="unmergingId = ''"
          @unmerge="unmerge(group)"
        />
      </div>
      <AdminTmdbActionBar
        v-if="merging || question"
        :question="question"
        @confirm="merge"
        @cancel="confirmingMerge = false"
      >
        <button
          type="button"
          class="editorial-button max-lg:col-span-2"
          :disabled="disabled || !kept"
          @click="askMerge"
        >
          <GitMerge :size="16" aria-hidden="true" />
          Fusionner dans {{ kept?.local_movie_id }}
          <AdminTmdbKey label="↵" />
        </button>
        <button
          type="button"
          class="editorial-button-outline whitespace-nowrap max-lg:px-2 min-[100rem]:hidden"
          @click="openSide"
        >
          <Search :size="16" aria-hidden="true" />
          Fusions possibles
          <AdminTmdbKey label="/" />
        </button>
        <button
          type="button"
          class="editorial-button-outline whitespace-nowrap max-lg:px-2 lg:ml-auto"
          @click="clear"
        >
          Effacer la sélection
          <AdminTmdbKey label="Échap" />
        </button>
      </AdminTmdbActionBar>
      <div
        v-else
        class="border-t-2 border-ink bg-canvas px-3 py-3 max-lg:sticky max-lg:bottom-0 lg:px-3.5 lg:py-[9px] min-[100rem]:hidden"
      >
        <button
          type="button"
          class="editorial-button-outline max-lg:w-full"
          @click="openSide"
        >
          <Search :size="16" aria-hidden="true" />
          Fusions possibles ({{ suggestions.length }})
          <AdminTmdbKey label="/" />
        </button>
      </div>
    </template>
    <AdminTmdbEmpty
      v-else-if="groups.loaded.value"
      text="Aucun regroupement à afficher"
    />

    <template #side>
      <section class="px-4 py-3.5">
        <div
          class="flex items-center justify-between gap-3 font-mono text-xs font-bold"
        >
          <h2>Fusions possibles</h2>
          <label>
            <span class="sr-only">Similarité</span>
            <select
              v-model.number="threshold"
              class="min-h-11 cursor-pointer bg-transparent lg:min-h-6"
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
        </div>
        <p
          v-if="groups.loaded.value && !suggestions.length"
          class="mt-2 text-sm text-muted"
        >
          Aucune fusion à proposer
        </p>
        <ul class="mt-1 divide-y divide-zinc-300">
          <li
            v-for="suggestion in suggestions"
            :key="suggestion.key"
            class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-2.5 py-2 text-[13px]"
          >
            <div class="min-w-0">
              <strong class="block leading-tight [overflow-wrap:anywhere]">{{
                suggestion.groups[0]!.title
              }}</strong>
              <span class="text-xs text-muted"
                >{{ countLabel(suggestion.groups.length, 'regroupement') }}
                ·
                {{
                  countLabel(
                    suggestion.groups.reduce(
                      (sum, { group }) => sum + group.members.length,
                      0,
                    ),
                    'film',
                  )
                }}<template
                  v-if="
                    suggestion.runtimeGap !== null &&
                    suggestion.runtimeGap >=
                      MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES
                  "
                >
                  ·
                  <strong class="whitespace-nowrap text-primary"
                    >écart {{ suggestion.runtimeGap }} min</strong
                  ></template
                ></span
              >
            </div>
            <span class="font-mono text-xs font-bold tabular-nums">{{
              percent(suggestion.score)
            }}</span>
            <button
              type="button"
              class="editorial-button-outline px-2.5 lg:min-h-[34px] lg:py-1"
              :class="isOpened(suggestion) ? 'bg-highlight' : ''"
              :aria-pressed="isOpened(suggestion)"
              @click="isOpened(suggestion) ? clear() : compare(suggestion)"
            >
              {{ isOpened(suggestion) ? 'Ouvert' : 'Comparer' }}
              <span class="sr-only">{{ suggestion.groups[0]!.title }}</span>
            </button>
          </li>
        </ul>
      </section>
    </template>
  </AdminTmdbWorkspace>
</template>
