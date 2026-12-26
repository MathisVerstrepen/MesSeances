<script setup lang="ts">
import type { AdminSyncPoint } from '~/types/api'
import { drawWeeks } from '~/utils/adminSyncOverviewCurve'

const props = defineProps<{ points: readonly AdminSyncPoint[]; now: number }>()
const WIDTH = 300
const HEIGHT = 30
const curves = computed(() => drawWeeks(props.points, props.now, WIDTH, HEIGHT))
</script>

<template>
  <svg
    :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
    preserveAspectRatio="none"
    class="block size-full overflow-hidden"
    fill="none"
    aria-hidden="true"
  >
    <path :d="curves.previous.area" fill="#d4d4d8" />
    <path
      :d="curves.current.line"
      class="stroke-ink"
      stroke-width="2"
      vector-effect="non-scaling-stroke"
    />
    <path
      v-for="(position, index) in curves.current.failures"
      :key="index"
      :d="`M${position} 0V${HEIGHT}`"
      class="stroke-primary"
      stroke-width="3"
      vector-effect="non-scaling-stroke"
    />
  </svg>
</template>
