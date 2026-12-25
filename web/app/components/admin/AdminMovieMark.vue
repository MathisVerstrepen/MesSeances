<script setup lang="ts">
import type { AdminMovieMark } from '~/utils/adminMovies'

defineProps<{ mark: AdminMovieMark | 'error' }>()

const labels = {
  error: 'Erreur',
  modified: 'Modifié',
  manual: 'Manuel',
  auto: 'Auto',
} as const
</script>

<template>
  <span
    v-if="mark === 'auto'"
    class="font-sans text-[13px] font-normal text-muted"
    >Auto</span
  >
  <span
    v-else
    class="inline-flex items-center gap-1.5 font-mono text-[11px] font-bold leading-none"
    :class="mark === 'modified' ? 'text-accent' : 'text-primary'"
    ><span
      class="size-2 shrink-0"
      :class="mark === 'modified' ? 'rounded-full bg-accent' : 'bg-primary'"
      aria-hidden="true"
    />{{ labels[mark] }}</span
  >
</template>
