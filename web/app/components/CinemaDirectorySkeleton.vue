<script setup lang="ts">
withDefaults(defineProps<{ rows?: number }>(), { rows: 6 })
</script>

<template>
  <div class="border-2 border-ink/20 bg-surface">
    <div
      v-for="row in rows"
      :key="row"
      class="flex flex-wrap items-center gap-x-4 gap-y-3 border-t-2 border-line px-4 py-3.5 first:border-t-0 sm:px-5"
    >
      <div class="min-w-0 flex-[1_1_18rem] space-y-2">
        <div class="skeleton h-4 w-2/3 max-w-72" />
        <div class="skeleton h-3 w-11/12 max-w-md" />
      </div>
      <div class="flex gap-1.5">
        <div class="skeleton h-5 w-12" />
        <div class="skeleton h-5 w-10" />
      </div>
      <div class="flex items-center gap-2 max-sm:w-full">
        <div class="skeleton h-11 w-36 max-sm:flex-1" />
        <div class="skeleton h-11 w-28 max-sm:flex-1" />
      </div>
    </div>
  </div>
</template>
