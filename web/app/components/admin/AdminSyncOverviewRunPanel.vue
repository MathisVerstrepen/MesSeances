<script setup lang="ts">
import type { Provider } from '~/types/api'
import { readSource, sourceName } from '~/utils/adminSyncOverview'
import type { SyncPlan } from '~/utils/adminSyncOverviewPlan'
import {
  formatPastRun,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

const props = defineProps<{ plan: SyncPlan }>()
const emit = defineEmits<{ open: [source: Provider] }>()

const clock = (instant: number | null) =>
  instant === null ? '' : formatPastRun(instant, instant)
const remaining = computed(() =>
  props.plan.steps.filter((step) =>
    ['running', 'pending'].includes(step.state),
  ),
)
const finished = computed(() =>
  props.plan.steps
    .filter((step) => !['running', 'pending'].includes(step.state))
    .toReversed(),
)
const heading =
  'mb-1.5 flex justify-between font-mono text-[11px] leading-[15px] font-bold'
const line =
  'grid h-11 w-full grid-cols-[18px_minmax(0,1fr)_auto_92px] items-center gap-2 px-3.5 text-left font-mono text-xs whitespace-nowrap enabled:hover:bg-accent-soft xl:h-[25px]'

function openTarget(target: string) {
  const source = readSource(target)
  if (source) emit('open', source)
}
</script>

<template>
  <div class="divide-y divide-line-hover">
    <section v-if="remaining.length" class="py-3">
      <h3 class="px-3.5" :class="heading">
        <span>{{ plan.all ? 'En cours et à suivre' : 'En cours' }}</span>
        <span>{{ remaining.length }}</span>
      </h3>
      <ul>
        <li v-for="step in remaining" :key="step.source">
          <button
            type="button"
            :class="[line, step.state === 'running' ? 'bg-[#dde7db]' : '']"
            @click="emit('open', step.source)"
          >
            <AdminSyncOverviewIcon
              :state="step.state === 'running' ? 'running' : 'pending'"
            />
            <span class="truncate font-sans text-[13px] font-bold">{{
              sourceName(step.source)
            }}</span>
            <span>{{
              step.state === 'running'
                ? clock(step.startsAt)
                : step.seconds
                  ? `vers ${clock(step.startsAt)}`
                  : ''
            }}</span>
            <span class="text-right">
              <template v-if="step.state === 'running'">
                {{ formatScheduleDuration(step.seconds ?? 0) }}
              </template>
              <template v-else-if="step.seconds">
                ≈ {{ formatScheduleDuration(step.seconds) }}
              </template>
            </span>
          </button>
        </li>
      </ul>
    </section>

    <section v-if="plan.queue.length" class="py-3">
      <h3 class="px-3.5" :class="heading">
        <span>File d’attente</span>
        <span>{{ plan.queue.length }}</span>
      </h3>
      <ol>
        <li v-for="waiting in plan.queue" :key="waiting.position">
          <button
            type="button"
            :class="line"
            :disabled="!readSource(waiting.target)"
            @click="openTarget(waiting.target)"
          >
            <b>{{ waiting.position }}</b>
            <span class="truncate font-sans text-[13px] font-bold">{{
              waiting.name
            }}</span>
            <span>{{
              waiting.scheduledFor === null
                ? 'Manuelle'
                : `Prévue ${clock(waiting.scheduledFor)}`
            }}</span>
            <span class="text-right">{{
              plan.endsAt === null ? '' : `vers ${clock(waiting.startsAt)}`
            }}</span>
          </button>
        </li>
      </ol>
    </section>

    <section v-if="finished.length" class="py-3">
      <h3 class="px-3.5" :class="heading">
        <span>Terminées</span>
        <span>{{ finished.length }}</span>
      </h3>
      <ul>
        <li v-for="step in finished" :key="step.source">
          <button
            type="button"
            :class="line"
            @click="emit('open', step.source)"
          >
            <AdminSyncOverviewIcon
              :state="step.state === 'succeeded' ? 'succeeded' : step.state === 'failed' ? 'failed' : 'empty'"
              :label="step.state === 'skipped' ? 'Ignorée' : undefined"
            />
            <span class="truncate font-sans text-[13px] font-bold">{{
              sourceName(step.source)
            }}</span>
            <span>{{ clock(step.startsAt) }}</span>
            <span class="text-right">{{
              step.seconds === null
                ? ''
                : formatScheduleDuration(step.seconds)
            }}</span>
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
