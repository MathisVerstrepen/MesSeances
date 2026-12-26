<script setup lang="ts">
import { LoaderCircle } from '@lucide/vue'
import * as maplibregl from 'maplibre-gl'
import type { Map as MapLibreMap } from 'maplibre-gl'
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url'
import type { AdminTheaterPosition } from '~/types/api'
import {
  batchAction,
  batchPoint,
  formatLocationScore,
  locationTag,
  theaterAddress,
} from '~/utils/adminTheaterLocations'
import { ignoreMissingIcons } from '~/utils/adminTheaterLocationMap'
import { createSnapshotQueue } from '~/utils/adminTheaterLocationSnapshots'

maplibregl.setWorkerUrl(workerUrl)

// One small map per cinema, to look before accepting.
const props = defineProps<{
  rows: readonly AdminTheaterPosition[]
  checked: ReadonlySet<string>
  saving: boolean
  /** Cinemas already settled while saving. */
  progress: number
  errors: ReadonlyMap<string, string>
}>()
const emit = defineEmits<{
  check: [id: string]
  clear: []
  save: []
}>()

const DRAW_TIMEOUT = 8000
const canvasBox = useTemplateRef<HTMLDivElement>('canvasBox')
const grid = useTemplateRef<HTMLElement>('grid')
const images = reactive(new Map<string, string>())
let map: MapLibreMap | null = null
let observer: IntersectionObserver | null = null

const cards = computed(() =>
  props.rows.map((row) => {
    const accept = batchAction(row) === 'accept'
    const suggestion = accept ? row.suggestion : null
    const foreign = suggestion?.same_city === false
    return {
      row,
      foreign,
      score: suggestion?.score ?? row.score,
      label: suggestion?.label ?? row.label ?? '',
      tag: accept ? null : locationTag(row, 'check'),
    }
  }),
)
const checkedRows = computed(() =>
  props.rows.filter((row) => props.checked.has(row.theater_id)),
)
const onlySuggestions = computed(() =>
  props.rows.every((row) => batchAction(row) === 'accept'),
)
const title = computed(() => {
  const count = props.rows.length
  const plural = count > 1 ? 's' : ''
  return onlySuggestions.value
    ? `${count} suggestion${plural} IGN`
    : `${count} position${plural} à valider`
})
const action = computed(() => {
  const count = checkedRows.value.length
  const verb = checkedRows.value.every((row) => batchAction(row) === 'accept')
    ? 'Accepter'
    : 'Valider'
  if (props.saving) return `${props.progress} sur ${count}…`
  return count > 1 ? `${verb} les ${count} cochées` : `${verb} la cochée`
})

function draw(point: { latitude: number; longitude: number }) {
  return new Promise<string | null>((resolve) => {
    if (!map) return resolve(null)
    const target = map
    const finish = () => {
      clearTimeout(timer)
      target.off('idle', finish)
      target
        .getCanvas()
        .toBlob(
          (blob) => resolve(blob ? URL.createObjectURL(blob) : null),
          'image/webp',
          0.8,
        )
    }
    // Slow tiles: the image shows what has arrived.
    const timer = setTimeout(finish, DRAW_TIMEOUT)
    target.on('idle', finish)
    target.jumpTo({ center: [point.longitude, point.latitude], zoom: 15 })
    target.triggerRepaint()
  })
}
const queue = createSnapshotQueue(draw)

function requestImage(id: string, visible: boolean) {
  const row = props.rows.find((item) => item.theater_id === id)
  const point = row && batchPoint(row)
  if (!point || images.has(id)) return
  if (!visible) return queue.cancel(id)
  queue.request(id, point, (image) => {
    if (image) images.set(id, image)
  })
}

function observeCards() {
  if (!observer) return
  observer.disconnect()
  for (const card of grid.value?.querySelectorAll('[data-batch-id]') ?? [])
    observer.observe(card)
}

function startMap() {
  if (!canvasBox.value) return
  try {
    const created = new maplibregl.Map({
      container: canvasBox.value,
      style: 'https://tiles.openfreemap.org/styles/liberty',
      center: [2.4, 46.6],
      zoom: 15,
      interactive: false,
      attributionControl: false,
      fadeDuration: 0,
      pixelRatio: 1,
      canvasContextAttributes: { preserveDrawingBuffer: true },
    })
    map = created
    ignoreMissingIcons(created)
    // Without a map, the cards still show the addresses.
    created.on('error', () => {})
    created.on('style.load', () => {
      observer = new IntersectionObserver(
        (entries) => {
          for (const { isIntersecting, target } of entries)
            if (target instanceof HTMLElement)
              requestImage(target.dataset.batchId ?? '', isIntersecting)
        },
        { root: grid.value, rootMargin: '200px' },
      )
      observeCards()
    })
  } catch {
    map = null
  }
}

watch(() => props.rows, observeCards, { flush: 'post' })
onMounted(startMap)
onBeforeUnmount(() => {
  observer?.disconnect()
  queue.dispose()
  map?.remove()
  map = null
})
</script>

<template>
  <section
    class="relative flex min-h-0 min-w-0 flex-col overflow-hidden bg-surface"
    :aria-label="title"
  >
    <div
      ref="canvasBox"
      class="absolute! -left-[1000px] h-40 w-[340px]"
      aria-hidden="true"
    ></div>
    <div
      class="flex min-h-[62px] shrink-0 items-center gap-3 border-b-2 border-ink bg-highlight px-4"
    >
      <h2 class="editorial-heading">{{ title }}</h2>
      <button
        type="button"
        class="editorial-button-outline ml-auto min-h-10 px-3 py-0"
        :disabled="saving"
        @click="emit('clear')"
      >
        Tout décocher
      </button>
    </div>
    <ul
      ref="grid"
      class="grid min-h-0 flex-1 auto-rows-max grid-cols-[repeat(auto-fill,minmax(250px,1fr))] gap-3.5 overflow-y-auto overscroll-contain p-3.5"
    >
      <li
        v-for="{ row, foreign, score, label, tag } in cards"
        :key="row.theater_id"
        :data-batch-id="row.theater_id"
      >
        <label
          class="relative flex h-full cursor-pointer flex-col border-2 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ink has-[:focus-visible]:ring-offset-4"
          :class="[
            foreign ? 'border-primary' : 'border-ink',
            checked.has(row.theater_id) ? 'outline-[3px] outline-offset-1 outline-accent' : '',
          ]"
        >
          <span class="absolute top-2 left-2 z-10 grid">
            <AdminTmdbCheck
              type="checkbox"
              :checked="checked.has(row.theater_id)"
              :disabled="saving"
              :aria-label="row.name"
              @change="emit('check', row.theater_id)"
            />
          </span>
          <span
            v-if="score !== undefined"
            class="absolute top-2 right-2 z-10 border-2 border-ink bg-surface px-1.5 font-mono text-[11px] font-bold"
            >{{
              formatLocationScore(score)
            }}</span
          >
          <span
            class="relative block h-40 overflow-hidden border-b-2 border-ink bg-[#f1ede4]"
          >
            <img
              v-if="images.has(row.theater_id)"
              :src="images.get(row.theater_id)"
              alt=""
              class="size-full object-cover"
            >
            <span
              class="absolute top-1/2 left-1/2 size-4 -translate-1/2 rounded-full border-[3px] border-white bg-accent outline-2 outline-ink"
              aria-hidden="true"
            ></span>
          </span>
          <span class="grid gap-0.5 px-2.5 py-2 text-xs">
            <span class="truncate text-[13px] font-bold" :title="row.name">{{
              row.name
            }}</span>
            <span class="truncate" :title="theaterAddress(row)">{{
              theaterAddress(row)
            }}</span>
            <span
              v-if="label"
              class="truncate"
              :class="foreign ? 'text-primary' : 'text-accent'"
              :title="label"
            >
              <strong>IGN</strong>
              {{ label }}
            </span>
            <span
              v-if="tag?.tone === 'alert' || foreign"
              class="truncate font-mono text-[11px] font-bold text-primary"
              >{{
                foreign ? 'Autre commune' : tag?.text
              }}</span
            >
            <span
              v-if="errors.has(row.theater_id)"
              class="font-semibold text-primary"
              role="alert"
              >{{
                errors.get(row.theater_id)
              }}</span
            >
          </span>
        </label>
      </li>
    </ul>
    <div
      class="flex min-h-[62px] shrink-0 items-center gap-3 border-t-2 border-ink px-3.5"
    >
      <AdminLocationMapCredits />
      <button
        type="button"
        class="editorial-button mr-[3px] ml-auto"
        :disabled="!checkedRows.length || saving"
        @click="emit('save')"
      >
        <LoaderCircle
          v-if="saving"
          :size="16"
          class="motion-safe:animate-spin"
          aria-hidden="true"
        />
        {{ action }}
        <AdminTmdbKey label="Ctrl ↵" />
      </button>
    </div>
  </section>
</template>
