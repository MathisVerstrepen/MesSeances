<script setup lang="ts">
withDefaults(defineProps<{ count?: number; release?: boolean }>(), {
  count: 12,
  release: false,
})
</script>

<template>
  <div
    class="grid grid-cols-2 gap-x-4 gap-y-8 sm:grid-cols-3 sm:gap-x-6 lg:grid-cols-4 xl:grid-cols-6"
  >
    <MovieCatalogCardSkeleton
      v-for="index in count"
      :key="index"
      :release="release"
    />
  </div>
</template>
