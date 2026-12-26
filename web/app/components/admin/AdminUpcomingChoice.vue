<script setup lang="ts">
import { Check, X } from '@lucide/vue'
import type { UpcomingReviewDecision } from '~/types/api'

// Decision on one film from its row. The active choice, pressed again, gives
// the film back to the review.
defineProps<{
  title: string
  decision: UpcomingReviewDecision
  disabled: boolean
}>()
const emit = defineEmits<{ choose: [choice: 'approved' | 'excluded'] }>()
</script>

<template>
  <div
    class="grid h-[30px] grid-cols-2 border-[1.5px] border-ink bg-surface font-mono text-[11.5px] font-bold"
    role="group"
    :aria-label="`Décision pour ${title}`"
  >
    <button
      type="button"
      :aria-pressed="decision === 'approved'"
      :disabled="disabled"
      class="flex cursor-pointer items-center justify-center gap-1 transition-colors hover:bg-highlight/50 focus-visible:ring-inset focus-visible:ring-offset-0 disabled:cursor-not-allowed aria-pressed:bg-highlight"
      @click="emit('choose', 'approved')"
    >
      <template v-if="decision === 'approved'">
        <Check :size="13" aria-hidden="true" />
        Gardé
      </template>
      <template v-else>Garder</template>
      <span class="sr-only">{{ title }}</span>
    </button>
    <button
      type="button"
      :aria-pressed="decision === 'excluded'"
      :disabled="disabled"
      class="flex cursor-pointer items-center justify-center gap-1 border-l-[1.5px] border-ink transition-colors hover:bg-primary-soft hover:text-primary focus-visible:ring-inset focus-visible:ring-offset-0 disabled:cursor-not-allowed aria-pressed:bg-primary aria-pressed:text-white"
      @click="emit('choose', 'excluded')"
    >
      <template v-if="decision === 'excluded'">
        <X :size="13" aria-hidden="true" />
        Exclu
      </template>
      <template v-else>Exclure</template>
      <span class="sr-only">{{ title }}</span>
    </button>
  </div>
</template>
