<script setup lang="ts">
import { adminSyncSourceBars } from '~/utils/adminSyncSourceBars'

const props = defineProps<{
  days: readonly number[]
  width: number
  height: number
  gap: number
}>()
const bars = computed(() =>
  adminSyncSourceBars(props.days, props.width, props.height, props.gap),
)
</script>

<template>
  <svg
    :viewBox="`0 0 ${width} ${height}`"
    preserveAspectRatio="none"
    class="block"
    aria-hidden="true"
  >
    <path :d="`M0 ${height - 0.5}H${width}`" class="stroke-line" />
    <path :d="bars.past" class="fill-line-hover" />
    <path :d="bars.upcoming" class="fill-ink" />
    <path
      :d="`M${bars.today - 0.5} 0V${height}`"
      class="stroke-accent"
      stroke-width="1.5"
    />
  </svg>
</template>
