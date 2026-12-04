<script setup lang="ts">
import type { Component } from 'vue'

// One action inside an ActionMenu; listen to its click.
defineProps<{ icon: Component; danger?: boolean }>()
</script>

<template>
  <button
    type="button"
    class="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm font-semibold"
    :class="danger ? 'text-primary hover:bg-primary-soft' : 'hover:bg-ink/5'"
  >
    <component :is="icon" :size="16" class="shrink-0" aria-hidden="true" />
    <slot />
  </button>
</template>
