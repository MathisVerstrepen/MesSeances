<script setup lang="ts">
import type { DecisionJob } from '~/utils/adminDecisionQueue'

// A decision the API refused, to send again or to give up.
defineProps<{ job: DecisionJob }>()
const { queue } = useAdminTmdbReview()
</script>

<template>
  <div
    class="editorial-alert mx-3 my-3 flex flex-wrap items-center gap-3 p-3 lg:mx-4 min-[100rem]:mx-5"
    role="alert"
  >
    <span class="min-w-0 flex-1 max-lg:basis-full">{{ job.error }}</span>
    <button
      type="button"
      class="editorial-button-outline lg:min-h-[34px] lg:py-1"
      @click="queue.retry([job.id])"
    >
      Réessayer
    </button>
    <button
      type="button"
      class="min-h-11 cursor-pointer font-mono text-xs font-bold underline underline-offset-2 lg:min-h-[34px]"
      @click="queue.discard(job.id)"
    >
      Abandonner
    </button>
  </div>
</template>
