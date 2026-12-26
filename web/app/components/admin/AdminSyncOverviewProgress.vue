<script setup lang="ts">
import { Clock3, LoaderCircle } from '@lucide/vue'
import { targetName, type SyncPlan } from '~/utils/adminSyncOverviewPlan'
import { sourceName } from '~/utils/adminSyncOverview'
import {
  formatPastRun,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

// Opens the detail of the running sync.
const props = defineProps<{ plan: SyncPlan; open: boolean }>()
const emit = defineEmits<{ open: [] }>()
const clock = (instant: number) => formatPastRun(instant, instant)
/** A long run is told in minutes. */
const elapsed = computed(() =>
  props.plan.elapsed >= 600
    ? `${Math.floor(props.plan.elapsed / 60)} min`
    : formatScheduleDuration(props.plan.elapsed),
)
const waiting = computed(() => props.plan.queue.length)
</script>

<template>
  <button
    type="button"
    class="flex min-h-11 min-w-0 flex-1 flex-wrap items-center gap-x-3 border-2 border-ink bg-surface px-3 py-2 text-left font-mono text-xs whitespace-nowrap hover:border-accent lg:h-9 lg:min-h-0 lg:py-0 lg:flex-nowrap"
    :style="{
      background: plan.job
        ? `linear-gradient(90deg, var(--color-highlight) ${plan.ratio * 100}%, var(--color-surface) ${plan.ratio * 100}%)`
        : undefined,
    }"
    :aria-pressed="open"
    @click="emit('open')"
  >
    <template v-if="plan.job">
      <LoaderCircle
        :size="16"
        class="shrink-0 motion-safe:animate-spin"
        aria-hidden="true"
      />
      <b>{{ targetName(plan.job.target) }}</b>
      <template v-if="plan.all">
        <b>{{ plan.done }}/{{ plan.steps.length }}</b>
        <b v-if="plan.current" class="truncate max-sm:hidden">{{
          sourceName(plan.current.source)
        }}</b>
      </template>
      <span class="ml-auto">
        {{ elapsed }}
        <template v-if="plan.endsAt !== null">
          · fin vers <b>{{ clock(plan.endsAt) }}</b>
        </template>
      </span>
    </template>
    <template v-else>
      <Clock3 :size="16" class="shrink-0" aria-hidden="true" />
      <b>File d’attente {{ waiting }}</b>
    </template>
  </button>
</template>
