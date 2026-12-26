<script setup lang="ts">
import { Maximize, Minus, Plus, RefreshCw } from '@lucide/vue'
import * as maplibregl from 'maplibre-gl'
import type { Map as MapLibreMap, Marker } from 'maplibre-gl'
import 'maplibre-gl/dist/maplibre-gl.css'
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url'
import type {
  AdminTheaterLocationCandidate,
  AdminTheaterPosition,
} from '~/types/api'
import {
  boundsOf,
  FRANCE_BOUNDS,
  ignoreMissingIcons,
  locationFeatures,
  type LocationBounds,
} from '~/utils/adminTheaterLocationMap'
import { createLocationPin } from '~/utils/adminTheaterLocationPin'
import {
  currentPoint,
  formatMove,
  type AdminLocationChoice,
} from '~/utils/adminTheaterLocations'
import {
  haversineDistanceKm,
  type GeographicPoint,
} from '~/utils/theaterDistance'

maplibregl.setWorkerUrl(workerUrl)

// One map for the whole page: every cinema, or the points of the open one.
const props = defineProps<{
  items: readonly AdminTheaterPosition[]
  open: AdminTheaterPosition | null
  candidates: readonly AdminTheaterLocationCandidate[]
  choice: AdminLocationChoice
  point: GeographicPoint | null
}>()
const emit = defineEmits<{
  open: [id: string]
  pick: [point: GeographicPoint]
  candidate: [index: number]
}>()

const STYLE_URL = 'https://tiles.openfreemap.org/styles/liberty'
const CINEMAS = 'admin-cinemas'
const MOVE = 'admin-move'
const CLOSE_ZOOM = 16
/** Marker step for an arrow key, in pixels at the current zoom. */
const NUDGE = 2
const NUDGES = new Map<string, readonly [number, number]>([
  ['ArrowUp', [0, -1]],
  ['ArrowDown', [0, 1]],
  ['ArrowLeft', [-1, 0]],
  ['ArrowRight', [1, 0]],
])

const container = useTemplateRef<HTMLDivElement>('container')
const ready = ref(false)
const failed = ref(false)
let map: MapLibreMap | null = null
let markers: Marker[] = []
let resizeObserver: ResizeObserver | null = null
/** A marker being dragged is not rebuilt under the pointer. */
let dragging = false
/** The view was framed here: a new size frames it again. */
let framed = false

const features = computed(() =>
  locationFeatures(props.items, props.open?.theater_id ?? null),
)
const former = computed(() => {
  const stored = props.open && currentPoint(props.open)
  return stored && props.choice.kind !== 'current' ? stored : null
})
const distance = computed(() =>
  former.value && props.point
    ? haversineDistanceKm(former.value, props.point)
    : null,
)
const hint = 'Carte. Flèches : déplacer. Plus et moins : zoomer.'

const duration = () =>
  window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 350

function fit(bounds: LocationBounds, animate = true) {
  if (!map) return
  framed = true
  const { clientWidth, clientHeight } = map.getContainer()
  const wide = clientWidth > 640
  map.fitBounds(bounds, {
    duration: ready.value && animate ? duration() : 0,
    maxZoom: CLOSE_ZOOM,
    // The pins stand above their point, under the address field.
    padding:
      props.open && clientHeight > 260
        ? {
            top: 116,
            bottom: clientHeight > 360 ? 60 : 36,
            left: wide ? 80 : 40,
            right: wide ? 90 : 70,
          }
        : // The names stand on the right of their point.
          bounds === FRANCE_BOUNDS
          ? 24
          : { top: 60, bottom: 90, left: 60, right: wide ? 180 : 60 },
  })
}

/** Everything about the open cinema, or every cinema. */
function fitAll(animate = true) {
  if (!props.open) {
    const points = features.value.features.map(({ geometry }) => ({
      latitude: geometry.coordinates[1] ?? 0,
      longitude: geometry.coordinates[0] ?? 0,
    }))
    const bounds = boundsOf(points)
    // One wrong point abroad must not hide the country.
    return fit(!bounds || points.length > 50 ? FRANCE_BOUNDS : bounds, animate)
  }
  const points: GeographicPoint[] = props.candidates.filter(
    (candidate, index) =>
      candidate.same_city ||
      (props.choice.kind === 'candidate' && props.choice.index === index),
  )
  const stored = currentPoint(props.open)
  const bounds = boundsOf(
    [...points, stored, props.point].filter((point) => point !== null),
  )
  fit(bounds ?? FRANCE_BOUNDS, animate)
}

/** Brings a point chosen in the list or in the field into sight. */
function reveal() {
  if (!map || !props.point || dragging) return
  const position: [number, number] = [
    props.point.longitude,
    props.point.latitude,
  ]
  const { x, y } = map.project(position)
  const { clientWidth, clientHeight } = map.getContainer()
  const visible =
    x > 40 && x < clientWidth - 60 && y > 110 && y < clientHeight - 30
  if (!visible) return fitAll()
  if (map.getZoom() < 12)
    map.easeTo({ center: position, zoom: CLOSE_ZOOM - 1, duration: duration() })
}

function pick(position: maplibregl.LngLat) {
  framed = false
  const { lng, lat } = position.wrap()
  emit('pick', {
    latitude: Number(lat.toFixed(6)),
    longitude: Number(lng.toFixed(6)),
  })
}

function nudge(event: KeyboardEvent, marker: Marker) {
  const step = NUDGES.get(event.key)
  if (!map || !step || event.ctrlKey || event.metaKey || event.altKey) return
  event.preventDefault()
  event.stopPropagation()
  const pixels = event.shiftKey ? NUDGE * 10 : NUDGE
  const { x, y } = map.project(marker.getLngLat())
  pick(map.unproject([x + step[0] * pixels, y + step[1] * pixels]))
}

function addMarker(element: HTMLElement, point: GeographicPoint) {
  const marker = new maplibregl.Marker({ element, anchor: 'bottom' })
    .setLngLat([point.longitude, point.latitude])
    .addTo(map!)
  // MapLibre names every marker « Map marker ».
  markers.push(marker)
  return marker
}

function addChosenMarker(point: GeographicPoint) {
  const { choice } = props
  const text =
    choice.kind === 'candidate'
      ? String(choice.index + 1)
      : choice.kind === 'current'
        ? '●'
        : '+'
  const label = 'Point choisi. Flèches : ajuster'
  const element = createLocationPin('chosen', text, label)
  const marker = addMarker(element, point).setDraggable(true)
  element.setAttribute('aria-label', label)
  element.addEventListener('keydown', (event) => nudge(event, marker))
  marker.on('dragstart', () => {
    dragging = true
  })
  marker.on('dragend', () => {
    dragging = false
    pick(marker.getLngLat())
  })
}

function drawMarkers() {
  if (!map) return
  const focused = markers.some((marker) =>
    marker.getElement().contains(document.activeElement),
  )
  for (const marker of markers) marker.remove()
  markers = []
  if (!props.open) return
  props.candidates.forEach((candidate, index) => {
    if (props.choice.kind === 'candidate' && props.choice.index === index)
      return
    const label = `Candidat ${index + 1} : ${candidate.label}`
    const element = createLocationPin('candidate', String(index + 1), label)
    element.addEventListener('click', (event) => {
      event.stopPropagation()
      emit('candidate', index)
    })
    addMarker(element, candidate)
    element.setAttribute('aria-label', label)
  })
  if (former.value) {
    const label = 'Position actuelle'
    const element = createLocationPin('former', '×', label)
    addMarker(element, former.value)
    element.setAttribute('aria-label', label)
  }
  if (former.value && props.point && (distance.value ?? 0) > 0.03) {
    const element = document.createElement('div')
    element.className =
      'pointer-events-none border-2 border-ink bg-surface px-2 py-0.5 font-mono text-sm font-bold text-accent'
    element.textContent = formatMove(distance.value ?? 0)
    markers.push(
      new maplibregl.Marker({ element })
        .setLngLat([
          (former.value.longitude + props.point.longitude) / 2,
          (former.value.latitude + props.point.latitude) / 2,
        ])
        .addTo(map),
    )
  }
  if (!props.point) return
  addChosenMarker(props.point)
  if (focused) markers.at(-1)?.getElement().focus({ preventScroll: true })
}

function setData(
  id: string,
  data: Parameters<maplibregl.GeoJSONSource['setData']>[0],
) {
  const source = map?.getSource(id)
  if (source instanceof maplibregl.GeoJSONSource) source.setData(data)
}

function moveLine() {
  const from = former.value
  const to = props.point
  return {
    type: 'FeatureCollection' as const,
    features:
      from && to
        ? [
            {
              type: 'Feature' as const,
              properties: {},
              geometry: {
                type: 'LineString' as const,
                coordinates: [
                  [from.longitude, from.latitude],
                  [to.longitude, to.latitude],
                ],
              },
            },
          ]
        : [],
  }
}

function addLayers(target: MapLibreMap) {
  target.addSource(CINEMAS, { type: 'geojson', data: features.value })
  target.addSource(MOVE, { type: 'geojson', data: moveLine() })
  target.addLayer({
    id: MOVE,
    type: 'line',
    source: MOVE,
    paint: {
      'line-color': '#1f6f78',
      'line-width': 3,
      'line-dasharray': [2, 1.5],
    },
  })
  target.addLayer({
    id: CINEMAS,
    type: 'circle',
    source: CINEMAS,
    paint: {
      'circle-radius': ['interpolate', ['linear'], ['zoom'], 5, 3, 12, 6],
      'circle-color': ['case', ['get', 'manual'], '#1f6f78', '#27272a'],
      'circle-stroke-color': '#ffffff',
      'circle-stroke-width': 1,
    },
  })
  if (!target.getStyle().glyphs) return
  target.addLayer({
    id: `${CINEMAS}-names`,
    type: 'symbol',
    source: CINEMAS,
    minzoom: 12,
    layout: {
      'text-field': ['get', 'name'],
      'text-font': ['Noto Sans Bold'],
      'text-size': 12,
      'text-anchor': 'left',
      'text-offset': [0.9, 0],
      'text-optional': true,
    },
    paint: {
      'text-color': '#27272a',
      'text-halo-color': '#ffffff',
      'text-halo-width': 2,
    },
  })
}

function onClick(event: maplibregl.MapMouseEvent) {
  if (!map) return
  if (props.open) return pick(event.lngLat)
  const { x, y } = event.point
  const [feature] = map.queryRenderedFeatures(
    [
      [x - 6, y - 6],
      [x + 6, y + 6],
    ],
    { layers: [CINEMAS] },
  )
  if (feature) emit('open', String(feature.properties.id))
}

function setCursor() {
  if (map) map.getCanvas().style.cursor = props.open ? 'crosshair' : ''
}

function removeMap() {
  resizeObserver?.disconnect()
  resizeObserver = null
  for (const marker of markers) marker.remove()
  markers = []
  ready.value = false
  const target = map
  map = null
  target?.remove()
}

function fail() {
  if (!map) return
  failed.value = true
  removeMap()
}

function createMap() {
  failed.value = false
  if (!container.value) return
  try {
    const created = new maplibregl.Map({
      container: container.value,
      style: STYLE_URL,
      bounds: FRANCE_BOUNDS,
      fitBoundsOptions: { padding: 24 },
      attributionControl: false,
      dragRotate: false,
      touchPitch: false,
      pitchWithRotate: false,
      locale: { 'Map.Title': hint },
    })
    map = created
    ignoreMissingIcons(created)
    created.touchZoomRotate.disableRotation()
    created.keyboard.disableRotation()
    // A missing tile leaves the map usable; a missing style does not.
    created.on('error', () => {
      if (!ready.value) fail()
    })
    created.on('style.load', () => {
      if (map !== created) return
      addLayers(created)
      ready.value = true
    })
    created.on('click', onClick)
    created.on('movestart', (event) => {
      if (event.originalEvent) framed = false
    })
    created.on('mousemove', CINEMAS, () => {
      if (!props.open) created.getCanvas().style.cursor = 'pointer'
    })
    created.on('mouseleave', CINEMAS, setCursor)
    created.getCanvas().addEventListener('webglcontextlost', fail)
    resizeObserver = new ResizeObserver(() => {
      map?.resize()
      if (framed) fitAll(false)
    })
    resizeObserver.observe(container.value)
    drawMarkers()
    setCursor()
    fitAll()
  } catch {
    failed.value = true
    removeMap()
  }
}

async function retry() {
  failed.value = false
  await nextTick()
  createMap()
}

watch(features, (data) => setData(CINEMAS, data))
watch(
  () => [props.open?.theater_id, props.candidates, props.choice, props.point],
  () => {
    drawMarkers()
    setData(MOVE, moveLine())
    setCursor()
  },
)
watch(
  [
    () => props.open?.theater_id,
    () => props.candidates,
    () => (props.open ? null : props.items),
  ],
  () => fitAll(),
  { flush: 'post' },
)
watch(() => props.point, reveal, { flush: 'post' })

onMounted(createMap)
onBeforeUnmount(removeMap)

const controls = computed(() => [
  { label: 'Zoomer', icon: Plus, run: () => map?.zoomIn() },
  { label: 'Dézoomer', icon: Minus, run: () => map?.zoomOut() },
  {
    label: props.open ? 'Tout voir' : 'France entière',
    icon: Maximize,
    run: () => fitAll(),
  },
])
</script>

<template>
  <div class="relative min-h-0 bg-[#f1ede4]" data-location-map>
    <div
      v-if="failed"
      class="absolute inset-0 flex flex-col items-center justify-center gap-3 p-6 text-center"
      role="alert"
    >
      <p class="font-semibold">Carte indisponible</p>
      <button type="button" class="editorial-button-outline" @click="retry">
        <RefreshCw :size="16" aria-hidden="true" />
        Réessayer
      </button>
    </div>
    <template v-else>
      <div ref="container" class="size-full"></div>
      <div
        class="absolute top-3 right-3 grid border-2 border-ink bg-ink gap-0.5"
        role="group"
        aria-label="Vue de la carte"
      >
        <button
          v-for="control in controls"
          :key="control.label"
          type="button"
          class="grid size-10 place-items-center bg-surface hover:bg-highlight"
          :aria-label="control.label"
          :title="control.label"
          @click="control.run()"
        >
          <component :is="control.icon" :size="16" aria-hidden="true" />
        </button>
      </div>
      <AdminLocationMapCredits
        class="absolute right-0 bottom-0 bg-surface/90 px-2 py-0.5"
      />
    </template>
  </div>
</template>
