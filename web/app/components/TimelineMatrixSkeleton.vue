<script setup lang="ts">
// Mirrors TimelineMatrix: hour ruler, label column and one lane of showtimes.
withDefaults(defineProps<{ rows?: number }>(), { rows: 4 })

const lanes = [
  [40, 330, 640],
  [180, 470, 820],
  [90, 520],
  [260, 600, 900],
]
</script>

<template>
  <div
    class="min-h-[max(24rem,calc(100vh-20rem))] overflow-hidden border-2 border-ink/20 bg-surface max-sm:min-h-64"
  >
    <div class="flex h-11 border-b-2 border-ink/20 bg-[#f1efe8]">
      <div
        class="hidden w-[184px] shrink-0 items-center border-r-2 border-ink/20 px-4 sm:flex"
      >
        <div class="skeleton h-2.5 w-16" />
      </div>
      <div class="flex flex-1 items-center gap-[7.5rem] overflow-hidden px-8">
        <div
          v-for="hour in 8"
          :key="hour"
          class="skeleton h-2.5 w-8 shrink-0"
        />
      </div>
    </div>
    <div
      v-for="row in rows"
      :key="row"
      class="flex flex-col border-b-2 border-ink/20 last:border-b-0 sm:flex-row"
    >
      <div
        class="flex h-16 shrink-0 flex-col justify-center gap-2 border-b-2 border-ink/20 bg-[#f1efe8] px-3 sm:h-auto sm:w-[184px] sm:border-r-2 sm:border-b-0 sm:px-4"
      >
        <div class="skeleton h-3.5 w-3/4" />
        <div class="skeleton h-2.5 w-1/2" />
      </div>
      <div class="relative h-[104px] flex-1 overflow-hidden">
        <div
          v-for="offset in lanes[(row - 1) % lanes.length]"
          :key="offset"
          class="skeleton absolute top-4 h-[72px] w-44 border-2 border-ink/20"
          :style="{ left: `${offset}px` }"
        />
      </div>
    </div>
  </div>
</template>
