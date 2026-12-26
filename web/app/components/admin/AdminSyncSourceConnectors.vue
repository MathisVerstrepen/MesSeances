<script setup lang="ts">
import { Check, LoaderCircle, X } from '@lucide/vue'
import type { AdminSyncSourceActivity } from '~/composables/useAdminSyncSources'
import type { Provider } from '~/types/api'
import { countLabel, formatCount } from '~/utils/adminTmdbReview'
import {
  parisDate,
  shortSourceDate,
  type AdminSyncSourceConnector,
} from '~/utils/adminSyncSources'
import { formatPastRun, formatRunDate } from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  connectors: readonly AdminSyncSourceConnector[]
  activity: ReadonlyMap<string, AdminSyncSourceActivity>
  now: number
}>()
const model = defineModel<Provider | null>({ required: true })

const cells = computed(() =>
  props.connectors.map((connector) => {
    const { provider, lastRunAt, failures, added, silent } = connector
    const activity = props.activity.get(provider)
    const at = lastRunAt === null ? null : Date.parse(lastRunAt)
    const today =
      lastRunAt !== null &&
      parisDate(lastRunAt) === parisDate(new Date(props.now).toISOString())
    const failing = failures.length > 0
    const badge = failing
      ? { text: 'Échec', label: '', tone: 'bg-primary text-white' }
      : added
        ? {
            text: `+${added}`,
            label: 'à activer',
            tone: 'bg-accent text-white',
          }
        : silent
          ? { text: `${silent}`, label: 'sans séance', tone: 'bg-amber-200' }
          : null
    return {
      ...connector,
      activity,
      failing,
      badge,
      run:
        at === null
          ? '—'
          : today
            ? formatPastRun(at, props.now)
            : shortSourceDate(parisDate(connector.lastRunAt ?? '')),
      runTitle:
        at === null
          ? 'Jamais synchronisé'
          : `Synchronisé le ${formatRunDate(at)}`,
    }
  }),
)
const enabled = computed(() =>
  props.connectors.reduce((total, connector) => total + connector.enabled, 0),
)

function choose(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const { value } = event.target
  model.value =
    props.connectors.find(({ provider }) => provider === value)?.provider ??
    null
}
</script>

<template>
  <div>
    <select
      class="h-11 w-full border-2 border-ink bg-surface px-2.5 text-base font-bold sm:text-sm lg:hidden"
      aria-label="Connecteur"
      :value="model ?? ''"
      @change="choose"
    >
      <option value="">Tous les connecteurs</option>
      <option v-for="cell in cells" :key="cell.provider" :value="cell.provider">
        {{ cell.label }}
        · {{ formatCount(cell.enabled) }}
        {{ cell.failing ? ' · Échec' : '' }}
      </option>
    </select>
    <div
      class="hidden auto-cols-fr grid-flow-col border-2 border-ink bg-surface lg:grid"
      role="group"
      aria-label="Connecteur"
    >
      <button
        type="button"
        class="grid h-13 min-w-0 content-center gap-[3px] px-2 text-left focus-visible:z-1 min-[100rem]:px-2.5"
        :class="model === null ? 'bg-highlight' : 'hover:bg-highlight/40'"
        :aria-pressed="model === null"
        @click="model = null"
      >
        <span class="truncate text-xs font-extrabold min-[100rem]:text-[13px]"
          >Tous</span
        >
        <span class="font-mono text-[11px] min-[100rem]:text-[11.5px]"
          >{{ formatCount(enabled) }}
          <span class="max-[99.99rem]:sr-only">actifs</span></span
        >
      </button>
      <button
        v-for="cell in cells"
        :key="cell.provider"
        type="button"
        class="grid h-13 min-w-0 content-center gap-[3px] border-l border-line-hover px-2 text-left focus-visible:z-1 min-[100rem]:px-2.5"
        :class="
          model === cell.provider
            ? 'bg-highlight'
            : cell.failing
              ? 'bg-primary-soft hover:bg-highlight/40'
              : 'hover:bg-highlight/40'
        "
        :aria-pressed="model === cell.provider"
        @click="model = cell.provider"
      >
        <span class="flex min-w-0 items-center justify-between gap-1.5">
          <span
            class="truncate text-xs font-extrabold min-[100rem]:text-[13px]"
            :title="cell.label"
            >{{
              cell.label
            }}</span
          >
          <span
            v-if="cell.badge"
            class="shrink-0 px-[5px] font-mono text-[11px] leading-[17px] font-bold"
            :class="cell.badge.tone"
            >{{ cell.badge.text }}
            <span v-if="cell.badge.label" class="sr-only">{{
              cell.badge.label
            }}</span></span
          >
        </span>
        <span
          class="flex items-center justify-between gap-1 font-mono text-[11px] whitespace-nowrap min-[100rem]:text-[11.5px]"
        >
          <span class="max-[99.99rem]:hidden">{{
            countLabel(cell.enabled, 'cinéma')
          }}</span>
          <span class="min-[100rem]:hidden">{{
            formatCount(cell.enabled)
          }}</span>
          <span
            v-if="cell.activity === 'running'"
            class="flex items-center gap-[3px] text-accent"
          >
            <LoaderCircle
              :size="12"
              stroke-width="3"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            en cours
          </span>
          <span v-else-if="cell.activity" class="text-accent">en file</span>
          <span
            v-else
            class="flex items-center gap-[3px]"
            :class="cell.failing ? 'text-primary' : ''"
            :title="cell.runTitle"
          >
            <template v-if="cell.lastRunAt">
              <X
                v-if="cell.failing"
                :size="12"
                stroke-width="3"
                aria-hidden="true"
              />
              <Check v-else :size="12" stroke-width="3" aria-hidden="true" />
            </template>
            {{ cell.run }}
          </span>
        </span>
      </button>
    </div>
  </div>
</template>
