<script setup lang="ts">
import { LoaderCircle } from '@lucide/vue'
import type { AdminTheater } from '~/types/api'
import {
  type AdminCinemaChange,
  isInFlight,
} from '~/composables/useAdminCinemaChanges'
import {
  adminCinemaSortLabels,
  cinemaCount,
  cinemaProviderLabels,
  isSmallCinemaPhoto,
  sortsDescendingFirst,
  type AdminCinemaSort,
} from '~/utils/adminCinemaFilters'
import { adminCinemaPhotoURL } from '~/utils/adminCinemaImages'
import { cinemaImagePosition } from '~/utils/cinemaImage'

const props = defineProps<{
  cinemas: AdminTheater[]
  current: string
  changes: ReadonlyMap<string, AdminCinemaChange>
  /** Shows the photos and their width instead of the chain. */
  photos: boolean
  sort: AdminCinemaSort
  descending: boolean
}>()
const emit = defineEmits<{
  open: [cinema: string]
  sort: [sort: AdminCinemaSort, descending: boolean]
}>()

const config = useRuntimeConfig()
const { origin } = window.location
const list = useTemplateRef<HTMLElement>('list')
useAdminCinemaRow(list, () => props.current)

const columns = computed<{ sort: AdminCinemaSort; class?: string }[]>(() =>
  props.photos
    ? [
        { sort: 'name' },
        { sort: 'city', class: 'max-[99.99rem]:hidden' },
        { sort: 'width', class: 'justify-self-end' },
        { sort: 'showtimes', class: 'justify-self-end' },
      ]
    : [
        { sort: 'name' },
        { sort: 'city' },
        { sort: 'provider', class: 'max-[99.99rem]:hidden' },
        { sort: 'showtimes', class: 'justify-self-end' },
      ],
)
const grid = computed(() =>
  props.photos
    ? 'grid-cols-[90px_minmax(0,1fr)_auto] lg:grid-cols-[72px_minmax(0,1fr)_58px_66px] xl:grid-cols-[114px_minmax(0,1fr)_58px_66px] min-[100rem]:grid-cols-[114px_minmax(0,24fr)_minmax(0,18fr)_76px_82px]'
    : 'grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[minmax(0,22fr)_minmax(0,15fr)_82px] min-[100rem]:grid-cols-[minmax(0,29fr)_minmax(0,19fr)_minmax(0,12fr)_82px]',
)

function changeSort(sort: AdminCinemaSort) {
  emit(
    'sort',
    sort,
    sort === props.sort ? !props.descending : sortsDescendingFirst(sort),
  )
}

function photo(cinema: AdminTheater) {
  const change = props.changes.get(cinema.theater_id)
  return change?.photo
    ? change.photo.thumbnail
    : adminCinemaPhotoURL(config.public.apiBase, cinema, origin, 800)
}

function position(cinema: AdminTheater) {
  const change = props.changes.get(cinema.theater_id)
  const own = change?.kind === 'photo' || change?.kind === 'focus'
  const focus = own ? change.focus : cinema.image?.focus
  return cinema.image || focus
    ? cinemaImagePosition({
        url: '',
        width: 1,
        height: 1,
        focus: focus ?? undefined,
      })
    : undefined
}
</script>

<template>
  <div
    class="grid h-9 shrink-0 overflow-hidden [scrollbar-gutter:stable] items-center gap-x-2.5 border-b-2 border-ink bg-highlight px-3.5 font-mono text-xs font-bold max-lg:hidden"
    :class="[grid, photos ? 'pl-2' : '']"
    role="group"
    aria-label="Trier"
  >
    <span v-if="photos" class="pl-1.5">Photo</span>
    <button
      v-for="column in columns"
      :key="column.sort"
      type="button"
      class="min-h-8 w-fit max-w-full cursor-pointer whitespace-nowrap hover:underline"
      :class="column.class"
      :aria-pressed="sort === column.sort"
      @click="changeSort(column.sort)"
    >
      {{ adminCinemaSortLabels[column.sort] }}
      <template v-if="sort === column.sort">
        <span aria-hidden="true">{{ descending ? '↓' : '↑' }}</span>
        <span class="sr-only">{{
          descending ? 'décroissant' : 'croissant'
        }}</span>
      </template>
    </button>
  </div>
  <ul
    ref="list"
    class="relative lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain lg:[scrollbar-gutter:stable]"
    aria-label="Cinémas"
  >
    <li
      v-for="cinema in cinemas"
      :key="cinema.theater_id"
      :data-current="cinema.theater_id === current"
      class="h-[58px] border-b border-line-hover/60 [content-visibility:auto]"
      :class="[
        photos
          ? '[contain-intrinsic-size:auto_44px] lg:h-11'
          : '[contain-intrinsic-size:auto_36px] lg:h-9',
        cinema.theater_id === current
          ? 'bg-highlight/50 font-bold shadow-[inset_0_0_0_2px_#27272a]'
          : 'bg-surface even:bg-canvas hover:bg-highlight/20',
      ]"
    >
      <button
        type="button"
        class="grid h-full w-full cursor-pointer items-center gap-x-2.5 px-3.5 text-left text-sm focus-visible:ring-inset focus-visible:ring-offset-0"
        :class="[grid, photos ? 'pl-2' : '']"
        :aria-current="cinema.theater_id === current ? 'true' : undefined"
        @click="emit('open', cinema.theater_id)"
      >
        <span
          v-if="photos"
          class="h-8 overflow-hidden border border-ink bg-subtle"
        >
          <img
            v-if="cinema.image || changes.get(cinema.theater_id)?.photo"
            :src="photo(cinema)"
            alt=""
            loading="lazy"
            decoding="async"
            class="h-full w-full object-cover object-[center_40%]"
            :style="position(cinema)"
          >
        </span>
        <span class="min-w-0">
          <span class="flex min-w-0 items-center gap-2">
            <span class="truncate">{{ cinema.name }}</span>
            <template v-if="changes.get(cinema.theater_id)">
              <LoaderCircle
                v-if="isInFlight(changes.get(cinema.theater_id)!)"
                :size="14"
                class="shrink-0 motion-safe:animate-spin"
                aria-label="Envoi en cours"
              />
              <AdminCinemaMark
                v-else-if="changes.get(cinema.theater_id)!.state === 'failed'"
                class="shrink-0"
                >Échec</AdminCinemaMark
              >
              <AdminCinemaMark v-else tone="change" class="shrink-0"
                >À envoyer</AdminCinemaMark
              >
            </template>
          </span>
          <span
            class="block truncate text-xs font-normal text-muted"
            :class="photos ? 'min-[100rem]:hidden lg:leading-tight' : 'lg:hidden'"
            >{{
              cinema.city
            }}</span
          >
        </span>
        <span
          class="min-w-0 truncate max-lg:hidden"
          :class="photos ? 'max-[99.99rem]:hidden' : ''"
          >{{
            cinema.city
          }}</span
        >
        <span
          v-if="!photos"
          class="min-w-0 truncate text-[13px] font-normal text-muted max-[99.99rem]:hidden"
          >{{
            cinemaProviderLabels[cinema.provider]
          }}</span
        >
        <span
          v-if="photos"
          class="flex items-center justify-self-end font-mono text-[11px] max-lg:hidden"
        >
          <template v-if="cinema.image">
            <AdminCinemaMark v-if="isSmallCinemaPhoto(cinema.image.width)"
              ><span class="sr-only">Trop petite, </span>
              {{ cinemaCount(cinema.image.width) }}</AdminCinemaMark
            >
            <template v-else>{{ cinemaCount(cinema.image.width) }}</template>
          </template>
        </span>
        <span class="justify-self-end tabular-nums"
          >{{ cinemaCount(cinema.upcoming_showtimes)
          }}<span class="sr-only"> séances</span></span
        >
      </button>
    </li>
  </ul>
</template>
