<script setup lang="ts">
import {
  ArrowRight,
  Bell,
  BellOff,
  Check,
  ChevronDown,
  Pencil,
} from '@lucide/vue'
import type {
  AccountNotification,
  NotificationMovie,
  NotificationRule,
} from '~/types/notifications'
import { cinemaMovieTarget } from '~/utils/cinemaMovieTarget'
import {
  formatNotificationTime,
  isImportantNotification,
  isPlanningNotificationKind,
  presentNotification,
  startsInLabel,
} from '~/utils/notifications'

// A notification row. The headline link covers the whole row; the film
// previews and the actions menu sit above it.
const props = defineProps<{
  item: AccountNotification
  now: Date
  /** Dense row for the bell panel: no type label, details or actions. */
  compact?: boolean
  /** Alert behind this notification, while it still exists. */
  rule?: NotificationRule | null
  disabled?: boolean
}>()
const emit = defineEmits<{
  open: [item: AccountNotification]
  read: [item: AccountNotification]
  'edit-rule': [rule: NotificationRule]
  'toggle-rule': [rule: NotificationRule, enabled: boolean]
}>()

const uid = useId()
const expanded = ref(false)
const view = computed(() => presentNotification(props.item, props.now))
const planning = computed(() => isPlanningNotificationKind(props.item.kind))
const important = computed(
  () => !props.compact && isImportantNotification(props.item.kind),
)
const time = computed(() =>
  formatNotificationTime(props.item.created_at, props.now),
)
// Films of a batch, or showtimes of a planning alert: up to three posters.
const posters = computed(() =>
  (planning.value
    ? (props.item.planning?.showtimes ?? []).map(
        (showtime) => showtime.poster_url,
      )
    : props.item.movies.map((movie) => movie.poster_url)
  ).slice(0, 3),
)
const hiddenPosters = computed(
  () =>
    (planning.value
      ? (props.item.planning?.total ?? 0)
      : props.item.movie_count) - posters.value.length,
)
const countdown = computed(() => {
  const showtime = props.item.planning?.showtimes[0]
  return props.item.kind === 'planning_reminder' && showtime
    ? startsInLabel(showtime.start_time, props.now)
    : ''
})
const cta = computed(() => {
  if (!important.value) return ''
  return props.item.kind === 'planning_change'
    ? 'Voir mon planning'
    : 'Voir les séances'
})
const expandable = computed(
  () =>
    !props.compact &&
    props.item.kind === 'cinema_activity' &&
    props.item.movie_count > 1 &&
    props.item.movies.length > 0,
)
const otherFilms = computed(
  () => props.item.movie_count - props.item.movies.length,
)
const hasMenu = computed(
  () => !props.compact && (!props.item.read || !!props.rule),
)

const STACK = {
  full: {
    box: 'h-[4.75rem] w-16',
    poster: 'h-[4.125rem] w-11',
    offsets: ['top-2.5 left-0', 'top-[0.3125rem] left-2.5', 'top-0 left-5'],
  },
  compact: {
    box: 'h-14 w-12',
    poster: 'h-12 w-8',
    offsets: ['top-2 left-0', 'top-1 left-2', 'top-0 left-4'],
  },
} as const
const stack = computed(() => STACK[props.compact ? 'compact' : 'full'])

// One cinema: open the film there; several: the film page.
function filmTarget(movie: NotificationMovie) {
  const theater = props.item.theaters[0]
  return theater && props.item.theater_count === 1
    ? cinemaMovieTarget(movie.slug, theater.id)
    : `/film/${encodeURIComponent(movie.slug)}`
}

function toggleFilms() {
  expanded.value = !expanded.value
  if (expanded.value && !props.item.read) emit('read', props.item)
}

function editRule() {
  if (props.rule) emit('edit-rule', props.rule)
}

function toggleRule() {
  if (props.rule) emit('toggle-rule', props.rule, !props.rule.enabled)
}
</script>

<template>
  <article
    class="group relative grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 py-3 pr-3 pl-7 transition-colors hover:bg-highlight/25"
    :class="[
      compact ? '' : 'sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:gap-x-4 sm:pr-4 sm:pl-8',
      item.read ? '' : 'bg-surface',
      important ? 'shadow-[inset_3px_0_0_var(--color-highlight)]' : '',
    ]"
  >
    <span
      v-if="!item.read"
      class="absolute top-[1.1rem] left-2.5 size-2 rounded-full bg-primary"
      aria-hidden="true"
    />
    <span
      aria-hidden="true"
      class="relative block shrink-0"
      :class="posters.length > 1 ? stack.box : ''"
    >
      <template v-if="posters.length > 1">
        <span
          v-for="(url, index) in posters"
          :key="index"
          class="absolute overflow-hidden border-2 border-ink bg-subtle"
          :class="[stack.poster, stack.offsets[index]]"
        >
          <img
            v-if="url"
            :src="url"
            alt=""
            loading="lazy"
            decoding="async"
            class="size-full object-cover"
          >
        </span>
        <span
          v-if="hiddenPosters > 0"
          class="absolute right-0 bottom-0 bg-ink px-1 font-mono text-[0.6rem] leading-4 font-bold text-white"
          >+{{ hiddenPosters }}</span
        >
      </template>
      <span
        v-else-if="posters[0]"
        class="block overflow-hidden border-2 border-ink bg-subtle"
        :class="compact ? 'h-[3.375rem] w-9' : 'h-[4.5rem] w-12'"
      >
        <img
          :src="posters[0]"
          alt=""
          loading="lazy"
          decoding="async"
          class="size-full object-cover"
        >
      </span>
      <NotificationKindIcon v-else :kind="item.kind" />
    </span>

    <div class="min-w-0">
      <p
        v-if="!compact"
        class="mb-0.5 flex items-center gap-1.5 text-xs font-semibold text-muted"
      >
        <NotificationKindIcon :kind="item.kind" size="xs" />{{ view.context }}
      </p>
      <p
        class="leading-snug [overflow-wrap:anywhere]"
        :class="[
          compact ? 'line-clamp-2 text-sm' : 'text-[0.95rem]',
          item.read ? 'font-medium' : 'font-bold',
        ]"
      >
        <NuxtLink
          :to="view.target"
          :prefetch="false"
          class="no-underline decoration-2 underline-offset-4 group-hover:underline after:absolute after:inset-0 after:content-['']"
          :aria-description="item.read ? undefined : 'Non lue'"
          @click="emit('open', item)"
          >{{
            view.headline
          }}</NuxtLink
        >
        <span
          v-if="countdown"
          class="ml-1.5 inline-block bg-ink px-1.5 align-[0.1em] font-mono text-[0.62rem] leading-4 font-bold whitespace-nowrap text-white uppercase"
          >{{
            countdown
          }}</span
        >
      </p>
      <p
        v-if="view.change"
        class="mt-0.5 text-muted [overflow-wrap:anywhere]"
        :class="compact ? 'text-xs' : 'text-sm'"
      >
        <span class="sr-only">Ancien horaire : </span
        ><s>{{ view.change.from }}</s><span aria-hidden="true"> → </span
        ><span class="sr-only">, nouvel horaire : </span
        ><span class="font-semibold text-ink">{{ view.change.to }}</span
        ><template v-if="view.detail && !compact">
          · {{ view.detail }}</template
        >
      </p>
      <p
        v-else-if="view.detail && !compact"
        class="mt-0.5 line-clamp-2 text-sm text-muted [overflow-wrap:anywhere]"
      >
        {{ view.detail }}
      </p>
      <time
        v-if="compact"
        :datetime="item.created_at"
        class="mt-0.5 block text-xs text-muted"
        >{{
          time
        }}</time
      >
      <span
        v-if="cta"
        aria-hidden="true"
        class="mt-2 inline-flex items-center gap-1.5 border-2 border-ink bg-surface px-2.5 py-1 font-mono text-[0.65rem] font-extrabold tracking-[0.06em] uppercase group-hover:bg-highlight"
        >{{ cta }}<ArrowRight :size="13" /></span
      >

      <div v-if="expandable" class="relative z-10 mt-1">
        <button
          type="button"
          class="inline-flex min-h-9 items-center gap-1 text-sm font-semibold decoration-2 underline-offset-4 hover:underline"
          :aria-expanded="expanded"
          :aria-controls="`${uid}-films`"
          @click="toggleFilms"
        >
          {{
            expanded ? 'Masquer les films' : `Voir les ${item.movie_count} films`
          }}
          <ChevronDown
            :size="16"
            class="transition-transform"
            :class="expanded ? 'rotate-180' : ''"
            aria-hidden="true"
          />
        </button>
        <ul
          v-if="expanded"
          :id="`${uid}-films`"
          class="mt-2 mb-1 flex flex-wrap gap-3"
          aria-label="Films"
        >
          <li v-for="movie in item.movies" :key="movie.slug">
            <NuxtLink
              :to="filmTarget(movie)"
              :prefetch="false"
              class="group/film flex w-[4.5rem] flex-col gap-1 text-xs leading-tight font-semibold no-underline"
              @click="emit('open', item)"
            >
              <span
                class="block h-[6.75rem] w-[4.5rem] overflow-hidden border-2 border-ink bg-subtle transition-shadow group-hover/film:shadow-[3px_3px_0_#27272a]"
                aria-hidden="true"
              >
                <img
                  v-if="movie.poster_url"
                  :src="movie.poster_url"
                  alt=""
                  loading="lazy"
                  decoding="async"
                  class="size-full object-cover"
                >
              </span>
              <span
                class="line-clamp-2 hyphens-auto break-words group-hover/film:underline"
                >{{
                  movie.title
                }}</span
              >
            </NuxtLink>
          </li>
          <li v-if="otherFilms > 0">
            <NuxtLink
              :to="view.target"
              :prefetch="false"
              class="grid h-[6.75rem] w-[4.5rem] place-items-center border-2 border-dashed border-ink p-1 text-center text-xs font-semibold no-underline hover:bg-surface"
              @click="emit('open', item)"
              >+{{ otherFilms }}&nbsp;autres</NuxtLink
            >
          </li>
        </ul>
      </div>
    </div>

    <div
      v-if="!compact"
      class="col-start-2 flex items-center justify-between gap-2 sm:col-start-3 sm:row-start-1 sm:flex-col sm:items-end"
    >
      <time
        :datetime="item.created_at"
        class="pt-0.5 text-xs whitespace-nowrap text-muted"
        >{{
          time
        }}</time
      >
      <ActionMenu
        v-if="hasMenu"
        class="z-10 -my-2 -mr-2"
        :label="`Actions pour « ${view.headline} »`"
        :disabled="disabled"
      >
        <template #default="{ close }">
          <ActionMenuItem
            v-if="!item.read"
            :icon="Check"
            @click="close();emit('read', item)"
          >
            Marquer comme lue
          </ActionMenuItem>
          <template v-if="rule">
            <ActionMenuItem :icon="Pencil" @click="close();editRule()">
              Modifier l’alerte
            </ActionMenuItem>
            <ActionMenuItem
              :icon="rule.enabled ? BellOff : Bell"
              @click="close();toggleRule()"
            >
              {{
                rule.enabled ? 'Mettre l’alerte en pause' : 'Réactiver l’alerte'
              }}
            </ActionMenuItem>
          </template>
        </template>
      </ActionMenu>
    </div>
  </article>
</template>
