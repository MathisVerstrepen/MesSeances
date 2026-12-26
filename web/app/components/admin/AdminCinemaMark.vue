<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'alert' | 'change' }>(), { tone: 'alert' })
</script>

<template>
  <span
    class="inline-flex min-w-0 items-center gap-1.5 font-mono text-[11px] font-bold leading-4 whitespace-nowrap"
    :class="tone === 'alert' ? 'text-primary' : 'text-accent'"
    ><span
      class="size-2 shrink-0"
      :class="tone === 'alert' ? 'bg-primary' : 'rounded-full bg-accent'"
      aria-hidden="true"
    /><span class="truncate"><slot /></span></span
  >
</template>
