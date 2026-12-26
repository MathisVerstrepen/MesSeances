<script setup lang="ts">
import { Undo2 } from '@lucide/vue'
import type { UpcomingReviewStep } from '~/composables/useAdminUpcomingMovies'
import { decisionSummary } from '~/utils/adminUpcomingView'

// The last decision and the way back from it.
const props = defineProps<{ step: UpcomingReviewStep; disabled: boolean }>()
const emit = defineEmits<{ undo: [] }>()
const text = computed(() =>
  decisionSummary(
    props.step.decision,
    props.step.films.map((film) => film.title),
  ),
)
</script>

<template>
  <div class="flex min-w-0 items-center gap-3 font-mono text-xs font-bold">
    <span class="truncate" role="status">{{ text }}</span>
    <button
      type="button"
      class="editorial-button-outline shrink-0 px-3 lg:min-h-[30px] lg:py-0"
      :disabled="disabled"
      @click="emit('undo')"
    >
      <Undo2 :size="13" aria-hidden="true" />
      Annuler
      <AdminTmdbKey label="Z" />
    </button>
  </div>
</template>
