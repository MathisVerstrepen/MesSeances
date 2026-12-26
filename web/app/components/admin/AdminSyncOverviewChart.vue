<script setup lang="ts">
import type { AdminSyncSourceRun } from '~/types/api'
import {
  curveMax,
  drawCurve,
  monthFrame,
  monthMarks,
  runSpots,
} from '~/utils/adminSyncOverviewCurve'
import { formatCount } from '~/utils/adminTmdbReview'

const props = defineProps<{
  runs: readonly AdminSyncSourceRun[]
  now: number
}>()
const WIDTH = 430
const HEIGHT = 76
const spots = computed(() => runSpots(props.runs))
const curve = computed(() =>
  drawCurve(spots.value, {
    ...monthFrame(props.now),
    width: WIDTH,
    height: HEIGHT,
    max: curveMax(spots.value),
  }),
)
const marks = computed(() => monthMarks(props.now))
const label = computed(() => {
  const values = spots.value.flatMap(({ showtimes }) =>
    showtimes === null ? [] : [showtimes],
  )
  if (!values.length) return 'Aucune séance sur 4 semaines'
  return `Séances sur 4 semaines : de ${formatCount(Math.min(...values))} à ${formatCount(Math.max(...values))}`
})
</script>

<template>
  <div role="img" :aria-label="label">
    <svg
      :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
      preserveAspectRatio="none"
      class="block h-[76px] w-full border-b-[1.5px] border-ink"
      fill="none"
      aria-hidden="true"
    >
      <path
        v-for="mark in marks"
        :key="mark.label"
        :d="`M${mark.position * WIDTH} 0V${HEIGHT}`"
        class="stroke-line"
        vector-effect="non-scaling-stroke"
      />
      <path :d="curve.area" fill="#d9e3d6" />
      <path
        :d="curve.line"
        class="stroke-ink"
        stroke-width="2"
        vector-effect="non-scaling-stroke"
      />
      <path
        v-for="(position, index) in curve.failures"
        :key="index"
        :d="`M${position} 0V${HEIGHT}`"
        class="stroke-primary"
        stroke-width="3"
        vector-effect="non-scaling-stroke"
      />
    </svg>
    <div class="relative h-4 font-mono text-[10px] text-muted">
      <span
        v-for="mark in marks"
        :key="mark.label"
        class="absolute top-0.5"
        :class="mark.position > 0.9 ? '-translate-x-full pr-0.5' : 'pl-0.5'"
        :style="{ left: `${mark.position * 100}%` }"
        >{{
          mark.label
        }}</span
      >
    </div>
  </div>
</template>
