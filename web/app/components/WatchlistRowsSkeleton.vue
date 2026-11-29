<script setup lang="ts">
withDefaults(defineProps<{ count?: number }>(), { count: 2 })
</script>

<template>
  <div>
    <div
      v-for="row in count"
      :key="row"
      class="flex items-center gap-3 border-b border-ink/20 py-4 sm:gap-4"
    >
      <div class="skeleton h-24 w-16 shrink-0" />
      <div class="min-w-0 flex-1 space-y-2">
        <div class="skeleton h-4 w-1/2 max-w-64" />
        <div class="skeleton h-3 w-1/3 max-w-40" />
      </div>
      <div class="skeleton size-11 shrink-0" />
    </div>
  </div>
</template>
