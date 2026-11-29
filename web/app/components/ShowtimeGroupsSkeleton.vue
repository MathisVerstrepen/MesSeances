<script setup lang="ts">
// Placeholder for grouped showtime lists:
// - `bar`: theater sections (film and city pages)
// - `poster`: movie groups on a single cinema page
// - `band`: movie groups across several cinemas (search results)
withDefaults(
  defineProps<{
    header?: 'bar' | 'poster' | 'band'
    layout?: 'boxes' | 'lines'
    groups?: number
    showtimes?: number
  }>(),
  { header: 'bar', layout: 'boxes', groups: 2, showtimes: 4 },
)
</script>

<template>
  <div
    :class="header === 'bar' ? 'space-y-10' : header === 'poster' ? 'space-y-8' : 'space-y-4'"
  >
    <div
      v-for="group in groups"
      :key="group"
      class="border-2 border-ink/20 bg-surface"
    >
      <div
        v-if="header === 'poster'"
        class="grid min-h-48 grid-cols-[96px_minmax(0,1fr)] items-end gap-5 border-b-2 border-ink/20 bg-[#f1efe8] p-4 sm:min-h-56 sm:grid-cols-[120px_minmax(0,1fr)] sm:p-5"
      >
        <div
          class="skeleton aspect-[2/3] w-24 border-2 border-ink/20 sm:w-30"
        />
        <div class="space-y-3 pb-1">
          <div class="skeleton h-7 w-3/4 max-w-80 sm:h-8" />
          <div class="skeleton h-3 w-24" />
        </div>
      </div>
      <div
        v-else-if="header === 'band'"
        class="flex items-center gap-4 border-b-2 border-ink/20 bg-[#f1efe8] px-4 py-4 sm:px-5 sm:py-5"
      >
        <div
          class="skeleton aspect-[2/3] w-16 shrink-0 border-2 border-ink/20 sm:w-[4.5rem]"
        />
        <div class="min-w-0 flex-1 space-y-2">
          <div class="skeleton h-6 w-2/3 max-w-80" />
          <div class="skeleton h-2.5 w-28" />
        </div>
      </div>
      <div
        v-else
        class="flex min-h-[4.75rem] flex-wrap items-center justify-between gap-2 border-b-2 border-ink/20 bg-[#f1efe8] px-4 py-4 sm:px-6"
      >
        <div class="skeleton h-6 w-56 max-w-full sm:h-7" />
        <div class="skeleton h-3 w-20" />
      </div>
      <div v-if="layout === 'lines'" class="divide-y-2 divide-ink/10">
        <div
          v-for="showtime in group === 1 ? showtimes : Math.max(1, showtimes - 2)"
          :key="showtime"
          class="flex items-center gap-4 p-4 sm:p-5"
        >
          <div class="skeleton h-7 w-14 shrink-0" />
          <div class="min-w-0 flex-1 space-y-2">
            <div class="skeleton h-3.5 w-1/2 max-w-64" />
            <div class="skeleton h-2.5 w-1/3 max-w-48" />
          </div>
          <div class="skeleton hidden h-11 w-28 shrink-0 sm:block" />
        </div>
      </div>
      <div
        v-else
        class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3 p-4 sm:grid-cols-[repeat(auto-fill,minmax(180px,1fr))] sm:gap-4 sm:p-6"
      >
        <div
          v-for="showtime in group === 1 ? showtimes : Math.max(1, showtimes - 2)"
          :key="showtime"
          class="flex min-h-32 flex-col justify-between border-2 border-ink/20 p-3"
        >
          <div class="skeleton h-7 w-20" />
          <div class="space-y-2">
            <div class="skeleton h-2 w-3/4" />
            <div class="skeleton h-2 w-1/2" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
