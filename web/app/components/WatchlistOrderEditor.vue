<script setup lang="ts">
import { ChevronDown, ChevronUp, Film, GripVertical } from '@lucide/vue'
import type {
  WatchlistItem,
  WatchlistTag,
  WatchlistViewMode,
} from '~/types/watchlist'
import { safePosterUrl } from '~/utils/safeImageUrl'
import {
  type WatchlistGroup,
  groupWatchlistItems,
} from '~/utils/watchlistGrouping'
import {
  moveWithinSection,
  reconcileWatchlistOrder,
} from '~/utils/watchlistOrder'
import { watchlistTagPalette } from '~/utils/watchlistTags'

const props = defineProps<{
  items: readonly WatchlistItem[]
  tags: readonly WatchlistTag[]
  mode: WatchlistViewMode
  filter: string
  initialOrder: readonly string[]
  shared: boolean
  customSort: boolean
  saving: boolean
  blocked: boolean
  error: string
}>()
const emit = defineEmits<{
  save: [slugs: string[], shared: boolean]
  cancel: []
}>()

// The draft always holds every committed film; sections only show a subset.
const committed = computed(() => props.items.map((item) => item.slug))
const draft = ref(reconcileWatchlistOrder(props.initialOrder, committed.value))
const baseline = computed(() =>
  reconcileWatchlistOrder(props.initialOrder, committed.value),
)
watch(committed, (slugs) => {
  draft.value = reconcileWatchlistOrder(draft.value, slugs)
})
// Sharing is part of the draft too: only "Enregistrer" applies it.
const shared = ref(props.shared)
let sharedEdited = false
watch(
  () => props.shared,
  (value) => {
    if (!sharedEdited) shared.value = value
  },
)
function editShared() {
  sharedEdited = true
}
const changed = computed(
  () =>
    shared.value !== props.shared ||
    draft.value.join(',') !== baseline.value.join(','),
)
const bySlug = computed(
  () => new Map(props.items.map((item) => [item.slug, item])),
)
const sections = computed<WatchlistGroup[]>(() => {
  const ordered = draft.value
    .map((slug) => bySlug.value.get(slug))
    .filter(
      (item): item is WatchlistItem =>
        !!item && (!props.filter || item.tag_ids.includes(props.filter)),
    )
  return props.mode === 'tags'
    ? groupWatchlistItems(ordered, props.tags, props.filter)
    : [{ id: 'list', name: '', color: null, items: ordered }]
})
const scope = computed(() =>
  shared.value
    ? 'Cet ordre s’applique aux vues Liste et Par tag.'
    : props.mode === 'tags'
      ? 'Cet ordre s’applique à la vue Par tag.'
      : 'Cet ordre s’applique à la vue Liste.',
)
const locked = computed(() => props.blocked || props.saving)
const root = useTemplateRef('root')
const heading = useTemplateRef('heading')
const announcement = ref('')
const dragging = ref('')
const rowKey = (sectionId: string, slug: string) => `${sectionId}:${slug}`
let drag: {
  section: string
  slug: string
  pointerId: number
  y: number
  frame: number
  pending: boolean
} | null = null

function announce(sectionId: string, slug: string) {
  const section = sections.value.find((value) => value.id === sectionId)
  const index = section?.items.findIndex((item) => item.slug === slug) ?? -1
  const title = bySlug.value.get(slug)?.title
  if (!section || index < 0 || !title) return
  announcement.value = `${title} : position ${index + 1} sur ${section.items.length}.`
}

async function moveTo(
  section: WatchlistGroup,
  slug: string,
  target: number,
  control: 'up' | 'down' | 'handle',
) {
  if (locked.value) return
  const next = moveWithinSection(
    draft.value,
    section.items.map((item) => item.slug),
    slug,
    target,
  )
  if (!next) return
  draft.value = next
  await nextTick()
  announce(section.id, slug)
  // A moved row loses focus; keep it on the same control, or its handle once disabled.
  const key = rowKey(section.id, slug)
  const controls = root.value?.querySelectorAll<HTMLButtonElement>(
    `[data-order-key="${key}"]`,
  )
  const buttons = [...(controls ?? [])]
  const same = buttons.find(
    (button) => button.dataset.orderControl === control && !button.disabled,
  )
  const handle = buttons.find(
    (button) => button.dataset.orderControl === 'handle',
  )
  ;(same ?? handle)?.focus()
}

function handleKey(
  event: KeyboardEvent,
  section: WatchlistGroup,
  slug: string,
  index: number,
) {
  const target =
    event.key === 'ArrowUp'
      ? index - 1
      : event.key === 'ArrowDown'
        ? index + 1
        : event.key === 'Home'
          ? 0
          : event.key === 'End'
            ? section.items.length - 1
            : null
  if (target === null) return
  event.preventDefault()
  void moveTo(section, slug, target, 'handle')
}

// Rows of the dragged section above the pointer give the dragged film's index.
function place() {
  if (!drag || drag.pending) return
  const current = drag
  const section = sections.value.find((value) => value.id === current.section)
  const list = root.value?.querySelector(
    `[data-order-section="${current.section}"]`,
  )
  if (!section || !list) return
  let target = 0
  for (const row of list.querySelectorAll<HTMLElement>('[data-order-slug]')) {
    if (row.dataset.orderSlug === current.slug) continue
    const rect = row.getBoundingClientRect()
    if (rect.top + rect.height / 2 < current.y) target++
  }
  const next = moveWithinSection(
    draft.value,
    section.items.map((item) => item.slug),
    current.slug,
    target,
  )
  if (!next) return
  draft.value = next
  current.pending = true
  void nextTick(() => {
    current.pending = false
  })
}

function autoScroll() {
  if (!drag) return
  // Leave room for the sticky site header and the action bar.
  const top = 150
  const bottom = window.innerHeight - 120
  const speed =
    drag.y < top
      ? -Math.min(16, Math.ceil((top - drag.y) / 6))
      : drag.y > bottom
        ? Math.min(16, Math.ceil((drag.y - bottom) / 6))
        : 0
  if (speed) {
    window.scrollBy(0, speed)
    place()
  }
  drag.frame = requestAnimationFrame(autoScroll)
}

function moveDrag(event: PointerEvent) {
  if (!drag || event.pointerId !== drag.pointerId) return
  event.preventDefault()
  drag.y = event.clientY
  place()
}

function endDrag(event?: PointerEvent) {
  if (!drag || (event && event.pointerId !== drag.pointerId)) return
  const { section, slug, frame } = drag
  cancelAnimationFrame(frame)
  drag = null
  dragging.value = ''
  window.removeEventListener('pointermove', moveDrag)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  if (event) announce(section, slug)
}

function startDrag(event: PointerEvent, sectionId: string, slug: string) {
  if (locked.value || drag || (event.pointerType === 'mouse' && event.button))
    return
  event.preventDefault()
  if (event.currentTarget instanceof HTMLElement)
    event.currentTarget.focus({ preventScroll: true })
  drag = {
    section: sectionId,
    slug,
    pointerId: event.pointerId,
    y: event.clientY,
    frame: 0,
    pending: false,
  }
  dragging.value = rowKey(sectionId, slug)
  // Listen on window: reordering moves the row, which may drop pointer capture.
  window.addEventListener('pointermove', moveDrag, { passive: false })
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  drag.frame = requestAnimationFrame(autoScroll)
}

watch(locked, (value) => {
  if (value) endDrag()
})
onMounted(() => heading.value?.focus({ preventScroll: true }))
onBeforeUnmount(() => endDrag())
</script>

<template>
  <div ref="root" class="mt-4" :class="{ 'select-none': dragging }">
    <div class="border-2 border-ink bg-subtle p-4">
      <h3
        id="watchlist-order-heading"
        ref="heading"
        tabindex="-1"
        class="text-lg font-bold focus-visible:outline-2 focus-visible:outline-offset-2"
      >
        Modifier l’ordre
      </h3>
      <p class="mt-1 text-sm">
        {{ scope }} Glissez un film par sa poignée ou utilisez les flèches.
      </p>
      <p v-if="filter" class="mt-1 text-sm">
        Seuls les films du tag sélectionné sont affichés. Les autres gardent
        leur place.
      </p>
      <p v-if="!customSort" class="mt-1 text-sm">
        L’enregistrement active le tri « Ordre personnalisé ».
      </p>
      <label
        class="mt-3 flex min-h-11 cursor-pointer items-center gap-3 text-sm font-semibold has-disabled:cursor-not-allowed has-disabled:opacity-60"
      >
        <input
          v-model="shared"
          type="checkbox"
          class="size-4 shrink-0 accent-ink"
          :disabled="locked"
          @change="editShared"
        >
        Même ordre pour les vues Liste et Par tag
      </label>
    </div>
    <p id="watchlist-order-help" class="sr-only">
      Utilisez les flèches haut et bas, Début ou Fin pour déplacer le film.
    </p>
    <p class="sr-only" aria-live="polite">{{ announcement }}</p>
    <div :class="mode === 'tags' ? 'mt-4 space-y-6 sm:space-y-8' : ''">
      <section
        v-for="section in sections"
        :key="section.id"
        :aria-labelledby="mode === 'tags' ? `watchlist-order-group-${section.id}` : 'watchlist-order-heading'"
      >
        <h4
          v-if="mode === 'tags'"
          :id="`watchlist-order-group-${section.id}`"
          class="flex items-baseline gap-2 text-lg font-bold"
        >
          <span
            v-if="section.color"
            aria-hidden="true"
            class="size-2.5 shrink-0 rounded-full"
            :style="{ backgroundColor: watchlistTagPalette[section.color].borderColor }"
          />
          <span class="min-w-0 [overflow-wrap:anywhere]">{{
            section.name
          }}</span>
          <span class="shrink-0 text-sm font-normal text-muted"
            >({{ section.items.length }})</span
          >
        </h4>
        <ol :data-order-section="section.id">
          <li
            v-for="(movie, index) in section.items"
            :key="movie.slug"
            :data-order-slug="movie.slug"
            class="flex items-center gap-2 border-b border-ink/20 py-2 sm:gap-3"
            :class="dragging === rowKey(section.id, movie.slug) ? 'relative z-10 bg-highlight shadow-[4px_4px_0_var(--color-ink)]' : 'bg-surface'"
          >
            <span
              class="w-7 shrink-0 text-right font-mono text-xs font-bold text-muted"
              aria-hidden="true"
              >{{
                index + 1
              }}</span
            >
            <img
              v-if="safePosterUrl(movie.poster_url)"
              :src="safePosterUrl(movie.poster_url) ?? undefined"
              alt=""
              loading="lazy"
              referrerpolicy="no-referrer"
              class="h-15 w-10 shrink-0 object-cover"
            >
            <div
              v-else
              class="flex h-15 w-10 shrink-0 items-center justify-center bg-subtle"
              aria-hidden="true"
            >
              <Film :size="18" />
            </div>
            <span class="min-w-0 flex-1 font-bold [overflow-wrap:anywhere]">{{
              movie.title
            }}</span>
            <div class="flex shrink-0 items-center">
              <button
                type="button"
                data-order-control="up"
                :data-order-key="rowKey(section.id, movie.slug)"
                class="flex size-11 items-center justify-center text-ink enabled:hover:bg-subtle disabled:opacity-30"
                :disabled="locked || index === 0"
                :aria-label="`Monter ${movie.title}`"
                @click="moveTo(section, movie.slug, index - 1, 'up')"
              >
                <ChevronUp :size="20" aria-hidden="true" />
              </button>
              <button
                type="button"
                data-order-control="down"
                :data-order-key="rowKey(section.id, movie.slug)"
                class="flex size-11 items-center justify-center text-ink enabled:hover:bg-subtle disabled:opacity-30"
                :disabled="locked || index === section.items.length - 1"
                :aria-label="`Descendre ${movie.title}`"
                @click="moveTo(section, movie.slug, index + 1, 'down')"
              >
                <ChevronDown :size="20" aria-hidden="true" />
              </button>
              <button
                type="button"
                data-order-control="handle"
                :data-order-key="rowKey(section.id, movie.slug)"
                class="flex size-11 touch-none items-center justify-center text-ink enabled:cursor-grab enabled:hover:bg-subtle enabled:active:cursor-grabbing disabled:opacity-30"
                :disabled="locked || section.items.length < 2"
                :aria-label="`Déplacer ${movie.title}, position ${index + 1} sur ${section.items.length}`"
                aria-describedby="watchlist-order-help"
                @pointerdown="startDrag($event, section.id, movie.slug)"
                @keydown="handleKey($event, section, movie.slug, index)"
              >
                <GripVertical :size="20" aria-hidden="true" />
              </button>
            </div>
          </li>
        </ol>
      </section>
    </div>
    <div
      class="sticky bottom-0 z-20 mt-4 flex flex-wrap items-center justify-end gap-3 border-2 border-ink bg-surface p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]"
    >
      <p v-if="error" role="alert" class="w-full text-sm text-primary">
        {{ error }}
      </p>
      <p class="mr-auto text-sm font-semibold max-sm:hidden">
        {{ changed ? 'Modifications non enregistrées' : 'Aucun changement' }}
      </p>
      <button
        type="button"
        class="account-secondary max-sm:flex-1"
        @click="emit('cancel')"
      >
        Annuler
      </button>
      <button
        type="button"
        class="account-primary max-sm:flex-[2]"
        :disabled="locked || (!changed && customSort)"
        :aria-busy="saving"
        @click="emit('save', [...draft], shared)"
      >
        Enregistrer
      </button>
    </div>
  </div>
</template>
