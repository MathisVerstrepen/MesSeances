<script setup lang="ts">
import { LoaderCircle, X } from '@lucide/vue'
import type { AdminTheater } from '~/types/api'
import {
  type AdminCinemaChange,
  isInFlight,
} from '~/composables/useAdminCinemaChanges'
import { isSmallCinemaPhoto } from '~/utils/adminCinemaFilters'
import { adminCinemaPhotoURL } from '~/utils/adminCinemaImages'
import { cinemaImagePosition } from '~/utils/cinemaImage'

const props = defineProps<{
  changes: AdminCinemaChange[]
  cinemas: ReadonlyMap<string, AdminTheater>
  current: number | null
}>()
const emit = defineEmits<{ open: [id: number]; remove: [id: number] }>()

const config = useRuntimeConfig()
const { origin } = window.location
const list = useTemplateRef<HTMLElement>('list')
useAdminCinemaRow(list, () => props.current)

const grid =
  'grid-cols-[72px_minmax(0,1fr)_104px] xl:grid-cols-[114px_minmax(0,1fr)_112px] min-[100rem]:grid-cols-[114px_minmax(0,11fr)_minmax(0,10fr)_112px]'

function cinema(change: AdminCinemaChange) {
  return change.cinema === null ? undefined : props.cinemas.get(change.cinema)
}

function photo(change: AdminCinemaChange) {
  const item = cinema(change)
  if (change.photo) return change.photo.thumbnail
  return item
    ? adminCinemaPhotoURL(config.public.apiBase, item, origin, 800)
    : ''
}

function position(change: AdminCinemaChange) {
  return change.focus
    ? cinemaImagePosition({ url: '', width: 1, height: 1, focus: change.focus })
    : undefined
}

function isSmall(change: AdminCinemaChange) {
  return !!change.photo && isSmallCinemaPhoto(change.photo.width)
}

/** What sending the change does. */
function action(change: AdminCinemaChange) {
  if (change.kind === 'focus') return 'Cadrage'
  if (change.kind === 'remove') return 'Supprime'
  return cinema(change)?.image ? 'Remplace' : 'Ajoute'
}
</script>

<template>
  <div
    class="flex shrink-0 overflow-hidden border-b-2 border-ink bg-highlight [scrollbar-gutter:stable]"
  >
    <div
      class="grid h-[34px] min-w-0 flex-1 items-center gap-x-2.5 pl-2 font-mono text-xs font-bold"
      :class="grid"
      aria-hidden="true"
    >
      <span class="pl-1.5">Photo</span>
      <span class="max-[99.99rem]:hidden">Fichier</span>
      <span>Cinéma</span>
      <span>État</span>
    </div>
    <span class="w-11" />
  </div>
  <ul
    ref="list"
    class="relative lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain lg:[scrollbar-gutter:stable]"
    aria-label="Photos à envoyer"
  >
    <li
      v-for="change in changes"
      :key="change.id"
      :data-current="change.id === current"
      class="flex h-11 border-b border-line-hover/60 [contain-intrinsic-size:auto_44px] [content-visibility:auto]"
      :class="change.id === current ? 'bg-highlight/50 shadow-[inset_0_0_0_2px_#27272a]' : 'bg-surface even:bg-canvas hover:bg-highlight/20'"
    >
      <button
        type="button"
        class="grid min-w-0 flex-1 cursor-pointer items-center gap-x-2.5 pl-2 text-left text-sm focus-visible:ring-inset focus-visible:ring-offset-0"
        :class="grid"
        :aria-current="change.id === current ? 'true' : undefined"
        @click="emit('open', change.id)"
      >
        <span class="h-8 overflow-hidden border border-ink bg-subtle">
          <img
            v-if="photo(change)"
            :src="photo(change)"
            alt=""
            loading="lazy"
            decoding="async"
            class="h-full w-full object-cover object-[center_40%]"
            :style="position(change)"
          >
        </span>
        <span
          class="truncate text-[13px] text-muted max-[99.99rem]:hidden"
          :title="change.source"
          >{{
            change.source
          }}</span
        >
        <span class="min-w-0">
          <span v-if="cinema(change)" class="block truncate">{{
            cinema(change)!.name
          }}</span>
          <AdminCinemaMark v-else-if="change.kind !== 'unreadable'"
            >À associer</AdminCinemaMark
          >
          <span
            v-if="change.source"
            class="block truncate text-xs leading-tight text-muted min-[100rem]:hidden"
            >{{
              change.source
            }}</span
          >
        </span>
        <span class="min-w-0 truncate text-[13px] text-muted">
          <span
            v-if="isInFlight(change)"
            class="flex items-center gap-1.5 font-mono text-xs font-bold text-ink"
          >
            <LoaderCircle
              :size="14"
              class="shrink-0"
              :class="{ 'motion-safe:animate-spin': change.state === 'sending' }"
              aria-hidden="true"
            />
            {{ change.state === 'sending' ? 'Envoi' : 'En attente' }}
          </span>
          <AdminCinemaMark v-else-if="change.kind === 'unreadable'"
            >Illisible</AdminCinemaMark
          >
          <AdminCinemaMark v-else-if="change.state === 'failed'"
            >Échec</AdminCinemaMark
          >
          <AdminCinemaMark v-else-if="isSmall(change)"
            >Trop petite</AdminCinemaMark
          >
          <template v-else-if="change.cinema !== null">{{
            action(change)
          }}</template>
        </span>
      </button>
      <button
        type="button"
        class="grid w-11 shrink-0 cursor-pointer place-items-center hover:text-primary focus-visible:ring-inset focus-visible:ring-offset-0 disabled:invisible"
        :aria-label="`Retirer ${change.source || cinema(change)?.name}`"
        title="Retirer"
        :disabled="isInFlight(change)"
        @click="emit('remove', change.id)"
      >
        <X :size="16" aria-hidden="true" />
      </button>
    </li>
  </ul>
</template>
