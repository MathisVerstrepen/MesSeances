<script setup lang="ts">
import { RefreshCw } from '@lucide/vue'
import { useModalDialog } from '~/composables/useModalDialog'
import type { AdminSyncScheduleItem } from '~/types/api'
import {
  delayedSchedules,
  estimateAll,
  type SourceDurations,
  type SyncPlan,
} from '~/utils/adminSyncOverviewPlan'
import { ADMIN_SYNC_SCHEDULE_PROVIDERS } from '~/utils/adminSyncScheduleTargets'
import {
  formatPastRun,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  plan: SyncPlan
  durations: SourceDurations
  now: number
  loadSchedules: () => Promise<readonly AdminSyncScheduleItem[]>
}>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
const schedules = shallowRef<readonly AdminSyncScheduleItem[] | null>(null)
const failed = ref(false)

const seconds = computed(() => estimateAll(props.durations))
/** It waits for what already runs or waits. */
const period = computed(() => {
  const last = props.plan.queue.at(-1)
  const from = last ? last.endsAt : (props.plan.endsAt ?? props.now)
  return { from, through: from + seconds.value * 1000 }
})
const waits = computed(
  () => props.plan.job !== null || props.plan.queue.length > 0,
)
const delayed = computed(() => {
  if (failed.value) return 'non chargées'
  if (!schedules.value) return '…'
  if (!seconds.value) return '—'
  const items = delayedSchedules(
    schedules.value,
    period.value.from,
    period.value.through,
  )
  return items.length
    ? items
        .map((item) => `${item.name} ${formatPastRun(item.at, item.at)}`)
        .join(', ')
    : 'aucune'
})
const lines = computed(() => [
  {
    label: 'Sources',
    value: `${ADMIN_SYNC_SCHEDULE_PROVIDERS.length}, l’une après l’autre`,
  },
  ...(waits.value
    ? [
        {
          label: 'Départ estimé',
          value: formatPastRun(period.value.from, props.now),
        },
      ]
    : []),
  {
    label: 'Durée habituelle',
    value: seconds.value ? `≈ ${formatEstimate(seconds.value)}` : '—',
  },
  {
    label: 'Fin estimée',
    value: seconds.value ? formatPastRun(period.value.through, props.now) : '—',
  },
  { label: 'Planifications retardées', value: delayed.value },
])

function formatEstimate(value: number): string {
  return value < 3600
    ? `${Math.max(1, Math.round(value / 60))} min`
    : formatScheduleDuration(value)
}

onMounted(async () => {
  try {
    schedules.value = await props.loadSchedules()
  } catch {
    failed.value = true
  }
})
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-[460px] overflow-y-auto border-2 border-ink bg-surface p-5 text-ink shadow-[8px_8px_0_#27272a] backdrop:bg-ink/45"
    aria-labelledby="sync-all-title"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('cancel')"
  >
    <h2 id="sync-all-title" class="editorial-heading text-[22px]">
      Tout synchroniser ?
    </h2>
    <dl class="mt-3 text-[13px]">
      <div
        v-for="line in lines"
        :key="line.label"
        class="flex justify-between gap-4 py-[5px]"
      >
        <dt class="shrink-0">{{ line.label }}</dt>
        <dd class="text-right font-mono font-bold">{{ line.value }}</dd>
      </div>
    </dl>
    <div class="mt-4 flex flex-wrap justify-end gap-2.5">
      <button
        type="button"
        class="editorial-button-outline"
        @click="emit('cancel')"
      >
        Annuler
      </button>
      <button type="button" class="editorial-button" @click="emit('confirm')">
        <RefreshCw :size="16" aria-hidden="true" />
        Tout synchroniser
      </button>
    </div>
  </dialog>
</template>
