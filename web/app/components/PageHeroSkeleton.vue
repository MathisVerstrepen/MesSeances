<script setup lang="ts">
// Breadcrumbs and editorial header card shared by discovery pages.
withDefaults(defineProps<{ dates?: boolean }>(), { dates: false })
</script>

<template>
  <div>
    <div class="mb-6 flex min-h-6 items-center gap-3">
      <div class="skeleton h-3 w-16" />
      <div class="skeleton h-3 w-20" />
      <div class="skeleton h-3 w-28" />
    </div>
    <div class="border-2 border-ink/20 bg-surface">
      <div class="space-y-5 p-5 sm:p-8 lg:p-10">
        <div class="skeleton h-3 w-28" />
        <div class="skeleton h-10 w-4/5 max-w-2xl sm:h-14 lg:h-16" />
        <div class="skeleton h-3 w-56 max-w-full" />
        <div class="space-y-2">
          <div class="skeleton h-4 w-full max-w-3xl" />
          <div class="skeleton h-4 w-2/3 max-w-xl" />
        </div>
      </div>
      <div
        v-if="dates"
        class="flex gap-2 overflow-hidden border-t-2 border-ink/20 bg-[#f1efe8] px-5 py-4 sm:px-8 lg:px-10"
      >
        <div v-for="day in 7" :key="day" class="skeleton h-14 w-16 shrink-0" />
      </div>
    </div>
  </div>
</template>
