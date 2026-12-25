<script setup lang="ts">
import { ArrowLeft, ChevronLeft, ChevronRight } from '@lucide/vue'
import { formatCount } from '~/utils/adminTmdbReview'

// Replaces the page header while a film takes the whole narrow screen.
defineProps<{ position: number; total: number }>()
const emit = defineEmits<{ back: []; move: [step: number] }>()
</script>

<template>
  <div
    class="flex items-center gap-2.5 border-b-2 border-ink bg-[#f8f7f2] px-3 py-1.5 lg:hidden"
  >
    <button
      type="button"
      class="editorial-button-outline size-11 p-0"
      aria-label="Retour à la liste"
      @click="emit('back')"
    >
      <ArrowLeft :size="18" aria-hidden="true" />
    </button>
    <span class="font-mono text-xs font-bold tabular-nums"
      >{{ formatCount(position + 1) }}
      / {{ formatCount(total) }}</span
    >
    <button
      type="button"
      class="editorial-button-outline ml-auto size-11 p-0"
      aria-label="Précédent"
      :disabled="position <= 0"
      @click="emit('move', -1)"
    >
      <ChevronLeft :size="18" aria-hidden="true" />
    </button>
    <button
      type="button"
      class="editorial-button-outline size-11 p-0"
      aria-label="Suivant"
      :disabled="position >= total - 1"
      @click="emit('move', 1)"
    >
      <ChevronRight :size="18" aria-hidden="true" />
    </button>
  </div>
</template>
