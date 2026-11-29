<script setup lang="ts">
withDefaults(defineProps<{ release?: boolean }>(), { release: false })
</script>

<template>
  <div class="min-w-0">
    <div class="skeleton aspect-[2/3] border-2 border-ink/20" />
    <div class="border-x-2 border-b-2 border-ink/20 bg-surface px-3 py-3">
      <div class="flex min-h-[2.5rem] flex-col justify-center gap-1.5">
        <div class="skeleton h-3.5 w-full" />
        <div class="skeleton h-3.5 w-2/3" />
      </div>
      <div class="flex min-h-5 items-center">
        <div class="skeleton h-2 w-1/2" />
      </div>
      <div v-if="release" class="mt-2 flex min-h-[1.21875rem] items-center">
        <div class="skeleton h-3 w-4/5" />
      </div>
    </div>
  </div>
</template>
