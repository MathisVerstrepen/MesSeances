<script setup lang="ts">
import { ArrowLeft, Power, PowerOff, RefreshCw } from '@lucide/vue'
import type { Provider } from '~/types/api'
import {
  expectedSyncDuration,
  type AdminSyncSourceImpact,
} from '~/utils/adminSyncSourceActions'
import { countLabel, formatCount } from '~/utils/adminTmdbReview'
import { formatRunDate } from '~/utils/adminSyncScheduleTime'
import type { AdminSyncSourceRow } from '~/utils/adminSyncSources'

const props = defineProps<{
  rows: readonly AdminSyncSourceRow[]
  impact: AdminSyncSourceImpact
  cities: ReadonlyMap<string, AdminSyncSourceRow[]>
  nextRuns: ReadonlyMap<string, string>
  busy: boolean
  drawer: boolean
}>()
const emit = defineEmits<{
  back: []
  clear: []
  enable: [launches: Provider[]]
  disable: []
}>()

/** Connectors left out of the syncs that follow an activation. */
const skipped = ref(new Set<Provider>())
const launches = computed(() =>
  props.impact.connectors
    .map(({ provider }) => provider)
    .filter((provider) => !skipped.value.has(provider)),
)
const covered = computed(() =>
  props.rows.filter((row) =>
    props.cities.get(row.citySlug)?.some((item) => item.id !== row.id),
  ),
)
const nextRun = computed(() => {
  const runs = props.impact.connectors
    .flatMap(({ provider }) => props.nextRuns.get(provider) ?? [])
    .map((run) => Date.parse(run))
  return runs.length ? formatRunDate(Math.min(...runs)) : '—'
})
const subtitle = computed(() => {
  const { connectors } = props.impact
  return connectors.length === 1
    ? connectors[0]?.label
    : countLabel(connectors.length, 'connecteur')
})

function toggleLaunch(provider: Provider) {
  if (!skipped.value.delete(provider)) skipped.value.add(provider)
}
</script>

<template>
  <section class="flex min-h-0 flex-1 flex-col" aria-label="Sélection">
    <header
      class="flex shrink-0 items-center gap-2 border-b-2 border-ink bg-highlight px-3.5 py-[9px]"
    >
      <button
        v-if="drawer"
        type="button"
        class="grid size-11 shrink-0 place-items-center border-2 border-ink bg-surface hover:bg-highlight"
        aria-label="Retour à la liste"
        @click="emit('back')"
      >
        <ArrowLeft :size="16" stroke-width="2.25" aria-hidden="true" />
      </button>
      <div class="min-w-0">
        <h2 class="editorial-heading text-lg leading-[1.15]" aria-live="polite">
          <template v-if="impact.allDisabled">
            {{ countLabel(impact.count, 'cinéma') }}
            à activer
          </template>
          <template v-else>
            {{ countLabel(impact.count, 'cinéma') }}
            sélectionné{{ impact.count > 1 ? 's' : '' }}
          </template>
        </h2>
        <p class="mt-0.5 truncate font-mono text-xs font-bold">
          {{ subtitle }}
        </p>
      </div>
      <button
        type="button"
        class="ml-auto min-h-11 shrink-0 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary xl:min-h-[34px]"
        @click="emit('clear')"
      >
        Tout décocher
      </button>
    </header>

    <div
      class="min-h-0 flex-1 divide-y divide-line-hover overflow-y-auto text-[13px]"
    >
      <template v-if="impact.allDisabled">
        <fieldset class="px-3.5 py-[13px]">
          <legend class="float-left mb-0.5 font-mono text-[11.5px] font-bold">
            À synchroniser ensuite
          </legend>
          <label
            v-for="item in impact.connectors"
            :key="item.provider"
            class="clear-both flex cursor-pointer items-center gap-2 py-1.5 max-xl:min-h-11"
          >
            <input
              type="checkbox"
              class="peer sr-only"
              :checked="!skipped.has(item.provider)"
              @change="toggleLaunch(item.provider)"
            >
            <AdminSyncSourceCheck
              class="peer-focus-visible:ring-2 peer-focus-visible:ring-accent peer-focus-visible:ring-offset-2"
              :checked="!skipped.has(item.provider)"
            />
            <b class="truncate">{{ item.label }}</b>
            <span class="text-[#5f5f68]">{{
              countLabel(item.count, 'cinéma')
            }}</span>
            <span class="ml-auto font-mono text-xs whitespace-nowrap">{{
              expectedSyncDuration(item)
            }}</span>
          </label>
        </fieldset>
        <div v-if="covered.length" class="px-3.5 py-[13px]">
          <h3
            class="mb-2 flex justify-between font-mono text-[11.5px] font-bold"
          >
            Ville déjà couverte
            <span>{{ covered.length }}</span>
          </h3>
          <ul>
            <li
              v-for="row in covered"
              :key="row.id"
              class="flex items-baseline gap-2 py-[3px]"
            >
              <b class="min-w-0 truncate" :title="row.name">{{ row.name }}</b>
              <span class="ml-auto font-mono text-xs whitespace-nowrap">{{
                row.city
              }}</span>
            </li>
          </ul>
        </div>
      </template>
      <dl
        v-else
        class="grid grid-cols-[150px_minmax(0,1fr)] gap-x-2.5 gap-y-1.5 px-3.5 py-[13px] [&_dt]:text-[#5f5f68]"
      >
        <dt>Actifs</dt>
        <dd class="font-bold">{{ formatCount(impact.enabled) }}</dd>
        <dt>Séances à venir</dt>
        <dd class="font-bold">{{ formatCount(impact.upcoming) }}</dd>
        <dt>Sans séance</dt>
        <dd class="font-bold">{{ formatCount(impact.silent) }}</dd>
        <dt>Prochaine synchro</dt>
        <dd>{{ nextRun }}</dd>
      </dl>
    </div>

    <footer
      class="flex shrink-0 gap-2.5 border-t-2 border-ink bg-canvas px-3.5 py-3 xl:[&>button]:h-[38px] xl:[&>button]:min-h-0 xl:[&>button]:py-0"
    >
      <button
        type="button"
        class="editorial-button-outline flex-auto px-3 whitespace-nowrap"
        :disabled="busy || impact.enabled === impact.count"
        @click="emit('enable', [])"
      >
        <Power :size="16" aria-hidden="true" />
        Activer
      </button>
      <button
        v-if="impact.allDisabled"
        type="button"
        class="editorial-button flex-auto grow-2 px-3 whitespace-nowrap"
        :disabled="busy || !launches.length"
        @click="emit('enable', launches)"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Activer et synchroniser
      </button>
      <button
        v-else
        type="button"
        class="editorial-button-danger flex-auto px-3 whitespace-nowrap"
        :disabled="busy"
        @click="emit('disable')"
      >
        <PowerOff :size="16" aria-hidden="true" />
        Désactiver
      </button>
    </footer>
  </section>
</template>
