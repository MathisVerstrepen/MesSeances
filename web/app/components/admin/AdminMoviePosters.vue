<script setup lang="ts">
import { Check, ExternalLink, RefreshCw } from '@lucide/vue'
import type { AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import { adminMovieFieldMark, adminMovieFieldValue } from '~/utils/adminMovies'
import {
  adminMoviePosterChoices,
  adminMoviePosterGroups,
  findAdminMoviePoster,
  posterLanguage,
  type AdminMoviePosterChoice,
  type AdminMoviePosterGroup,
} from '~/utils/adminMoviePosters'

const POSTER_BATCH = 48

const props = defineProps<{ item: AdminMovieItem; drafts: AdminMovieDrafts }>()

const api = useMesSeancesApi()
const { posters, status, show, load, reset } = useAdminMoviePosters(
  api.adminMoviePosters,
)
const group = ref<AdminMoviePosterGroup>('all')
const shown = ref(POSTER_BATCH)
const list = ref<HTMLElement | null>(null)

const draft = computed(() => props.drafts.drafts.get(props.item.id))
const disabled = computed(() => props.drafts.pending.has(props.item.id))
const mark = computed(() =>
  adminMovieFieldMark(props.item, draft.value, 'poster_url'),
)
const currentUrl = computed(() => {
  const value = adminMovieFieldValue(props.item, draft.value, 'poster_url')
  return value === null || Array.isArray(value) ? null : String(value)
})
const currentDetail = computed(() => {
  const poster = findAdminMoviePoster(posters.value, currentUrl.value)
  if (poster)
    return `${posterLanguage(poster)} · ${poster.width} × ${poster.height}`
  return currentUrl.value && status.value === 'ready' ? 'Hors TMDB' : ''
})
const groups = computed(() => adminMoviePosterGroups(posters.value))
const choices = computed(() =>
  adminMoviePosterChoices(props.item, draft.value, posters.value, group.value),
)
const empty = computed(() => status.value === 'ready' && !posters.value.length)

function pick(choice: AdminMoviePosterChoice) {
  if (disabled.value) return
  if (choice.url === null) props.drafts.restore(props.item.id, 'poster_url')
  else props.drafts.stage(props.item.id, 'poster_url', choice.url)
}

function pickDigit(digit: number) {
  const choice = choices.value.find((candidate) => candidate.digit === digit)
  if (choice) pick(choice)
}

function selectGroup(value: AdminMoviePosterGroup) {
  group.value = value
  shown.value = POSTER_BATCH
  list.value?.scrollTo({ top: 0, left: 0 })
}

// Some films have more than 400 posters: the list grows as it scrolls.
function growList() {
  const element = list.value
  if (!element || shown.value >= choices.value.length) return
  const below =
    element.scrollHeight - element.scrollTop - element.clientHeight < 600
  const after =
    element.scrollWidth - element.scrollLeft - element.clientWidth < 600
  if (below && after) shown.value += POSTER_BATCH
}

watch(
  () => props.item.id,
  (id) => {
    selectGroup('all')
    show(id)
  },
  { immediate: true },
)
onBeforeUnmount(reset)

defineExpose({ pickDigit })
</script>

<template>
  <div
    class="grid grid-cols-[112px_minmax(0,1fr)] gap-4 border-b-2 border-ink pb-3.5 lg:grid-cols-[150px_minmax(0,1fr)] @[740px]:grid-cols-[176px_minmax(0,1fr)]"
  >
    <div>
      <p class="mb-1 flex min-h-4 items-center gap-1.5 text-xs font-bold">
        Affiche
        <AdminMovieMark v-if="mark !== 'auto'" :mark="mark" />
      </p>
      <PosterImage
        :src="currentUrl"
        :alt="`Affiche de ${item.values.title}`"
        sizes="176px"
        class="aspect-[2/3] w-full border-2 border-ink bg-[#e8e6de] shadow-[4px_4px_0_#27272a]"
        image-class="size-full object-cover"
        fallback-class="text-muted"
        fallback-variant="icon-only"
      />
      <p class="mt-3 font-mono text-[11px] font-bold">{{ currentDetail }}</p>
    </div>

    <div
      class="min-w-0"
      role="group"
      aria-label="Affiches TMDB"
      :aria-busy="status === 'loading'"
    >
      <div
        v-if="status === 'error'"
        class="flex h-full min-h-40 flex-col items-center justify-center gap-3 border-2 border-dashed border-primary bg-primary-soft p-4 text-center"
        role="alert"
      >
        <p class="text-sm font-semibold text-primary">
          Impossible de charger les affiches TMDB.
        </p>
        <button
          type="button"
          class="editorial-button-outline"
          @click="load(item.id)"
        >
          <RefreshCw :size="16" aria-hidden="true" />
          Réessayer
        </button>
      </div>
      <div
        v-else-if="empty && !choices.length"
        class="flex h-full min-h-40 flex-col items-center justify-center gap-3.5 border-2 border-dashed border-ink bg-canvas p-4 text-center"
      >
        <p class="text-sm font-semibold" role="status">Aucune affiche TMDB</p>
        <NuxtLink
          to="/admin/tmdb-matches"
          target="_blank"
          class="editorial-button-outline"
        >
          Correspondances TMDB
          <ExternalLink :size="14" aria-hidden="true" />
        </NuxtLink>
      </div>
      <template v-else>
        <div
          class="mb-2.5 flex min-h-[30px] gap-1.5 overflow-x-auto max-lg:[scrollbar-width:none]"
          role="group"
          aria-label="Langue des affiches"
        >
          <template v-if="status === 'ready' && posters.length">
            <button
              v-for="option in groups"
              :key="option.value"
              type="button"
              class="min-h-[30px] shrink-0 border-2 border-ink px-2 font-mono text-[11px] font-bold whitespace-nowrap focus-visible:ring-inset focus-visible:ring-offset-0"
              :class="group === option.value ? 'bg-ink text-white' : 'bg-surface hover:bg-highlight'"
              :aria-pressed="group === option.value"
              @click="selectGroup(option.value)"
            >
              {{ option.label }}
              <span class="opacity-70">{{ option.count }}</span>
            </button>
          </template>
          <p
            v-else-if="empty"
            class="self-center text-xs font-semibold"
            role="status"
          >
            Aucune affiche TMDB
          </p>
          <span v-else class="sr-only" role="status"
            >Chargement des affiches…</span
          >
        </div>
        <ul
          ref="list"
          class="flex gap-2 overflow-x-auto p-1 pb-2.5 [scrollbar-width:thin] lg:grid lg:h-[340px] lg:grid-cols-3 lg:content-start lg:gap-y-2.5 lg:overflow-y-auto lg:pr-2 @[560px]:lg:grid-cols-4 @[680px]:lg:grid-cols-5 @[740px]:lg:h-[330px] @[740px]:lg:grid-cols-6"
          aria-label="Affiches disponibles"
          @scroll.passive="growList"
        >
          <li
            v-for="choice in choices.slice(0, shown)"
            :key="choice.url ?? 'auto'"
            class="max-lg:w-[84px] max-lg:shrink-0"
          >
            <button
              type="button"
              class="relative block w-full border-2 border-ink text-left font-mono text-[10px] font-bold focus-visible:ring-ink"
              :class="choice.selected ? 'bg-highlight outline-3 outline-offset-1 outline-accent' : choice.automatic ? 'bg-subtle hover:bg-highlight' : 'bg-surface hover:bg-highlight'"
              :disabled="disabled"
              :aria-pressed="choice.selected"
              :aria-label="choice.label"
              @click="pick(choice)"
            >
              <PosterImage
                :src="choice.image"
                alt=""
                sizes="100px"
                class="aspect-[2/3] w-full bg-[#e8e6de]"
                image-class="size-full object-cover"
                fallback-class="text-muted"
                fallback-variant="icon-only"
              />
              <span
                v-if="choice.digit !== null"
                class="absolute top-0 left-0 min-w-[18px] bg-ink px-[3px] py-px text-center text-white max-lg:hidden"
                aria-hidden="true"
                >{{
                  choice.digit
                }}</span
              >
              <span
                class="flex items-center gap-1 border-t-2 border-ink px-1 py-0.5 leading-[14px] whitespace-nowrap"
                ><span class="truncate">{{ choice.caption }}</span>
                <Check
                  v-if="choice.selected"
                  :size="11"
                  :stroke-width="3"
                  class="shrink-0"
                  aria-hidden="true"
                /></span
              >
            </button>
          </li>
          <template v-if="status === 'loading'">
            <li
              v-for="placeholder in 11"
              :key="`loading-${placeholder}`"
              class="skeleton aspect-[2/3] border-2 border-ink/20 max-lg:w-[84px] max-lg:shrink-0"
              aria-hidden="true"
            />
          </template>
        </ul>
      </template>
    </div>
  </div>
</template>
