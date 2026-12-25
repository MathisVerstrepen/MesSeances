<script setup lang="ts">
import type {
  AdminSyncScheduleRow,
  SlotScale,
} from '~/utils/adminSyncSchedulePlan'

// From the departure: usual duration, longest one, and the next departure.
const props = defineProps<{
  row: AdminSyncScheduleRow | null
  scale: SlotScale
}>()

const percent = (minutes: number) =>
  Math.min(100, (minutes / props.scale.minutes) * 100)
const longest = computed(() => (props.row?.longest ?? 0) / 60)
const overflow = computed(() => {
  const margin = props.row?.margin ?? 0
  return margin < 0 ? Math.min(-margin / 60, longest.value) : 0
})
const nextDeparture = computed(() => {
  const gap = props.row?.gap ?? 0
  return gap > 0 && gap <= props.scale.minutes ? gap : null
})
</script>

<template>
  <span class="relative block h-full overflow-hidden" aria-hidden="true">
    <span
      v-for="tick in scale.ticks"
      :key="tick"
      class="absolute -inset-y-px w-px bg-line"
      :style="{ left: `${percent(tick)}%` }"
    />
    <template v-if="row">
      <span
        v-if="nextDeparture !== null"
        class="absolute top-0.5 bottom-px z-2 w-0.5 bg-accent"
        :style="{ left: `${percent(nextDeparture)}%` }"
      />
      <span
        v-if="row.median === null"
        class="absolute top-1.5 left-0 h-3 w-2 border-[1.5px] border-ink bg-surface"
      />
      <template v-else>
        <span
          class="absolute top-2.5 left-0 h-1 bg-line-hover"
          :style="{ width: `${percent(longest)}%` }"
        />
        <span
          class="absolute top-1.5 left-0 h-3 bg-ink"
          :style="{ width: `${percent(row.median / 60)}%` }"
        />
        <span
          v-if="overflow"
          class="absolute top-1.5 z-3 h-3 border-[1.5px] border-amber-800 bg-amber-200"
          :style="{
            left: `min(${percent(longest - overflow)}%, 100% - 6px)`,
            width: `max(6px, ${percent(longest) - percent(longest - overflow)}%)`,
          }"
        />
      </template>
    </template>
  </span>
</template>
