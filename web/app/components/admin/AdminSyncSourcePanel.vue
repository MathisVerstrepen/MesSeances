<script setup lang="ts">
import {
  ArrowLeft,
  ArrowUpRight,
  ChevronDown,
  ChevronUp,
  Power,
  PowerOff,
  RefreshCw,
} from '@lucide/vue'
import type { AdminSyncSourceShowtimesResponse } from '~/types/api'
import { describeConnectorFailure } from '~/utils/adminSyncSourceActions'
import { countLabel, formatCount } from '~/utils/adminTmdbReview'
import { PAST_BAR_DAYS } from '~/utils/adminSyncSourceBars'
import {
  longSourceDate,
  parisDate,
  shortSourceDate,
  type AdminSyncSourceConnector,
  type AdminSyncSourceRow,
} from '~/utils/adminSyncSources'
import { formatPastRun, formatRunDate } from '~/utils/adminSyncScheduleTime'

const MAX_NEIGHBOURS = 6

const props = defineProps<{
  row: AdminSyncSourceRow
  /** Absent for a cinema of a chain. */
  connector: AdminSyncSourceConnector | undefined
  neighbours: readonly AdminSyncSourceRow[]
  showtimes: AdminSyncSourceShowtimesResponse | null
  now: number
  busy: boolean
  /** Shown over the page rather than beside the table. */
  drawer: boolean
  position: { first: boolean; last: boolean }
  selectedCount: number
}>()
const emit = defineEmits<{
  step: [delta: -1 | 1]
  back: []
  city: []
  enable: [sync: boolean]
  disable: [relaunch: boolean]
  relaunch: []
}>()

const headline = computed(() => {
  const { state, stateLabel, lastPastDate, published } = props.row
  if (state !== 'silent') return stateLabel
  if (lastPastDate) return 'Aucune séance à venir'
  return published ? 'Jamais de séance reçue' : 'Jamais publié'
})
const failure = computed(() => {
  const { row, connector } = props
  const [latest] = connector?.failures ?? []
  if (row.state !== 'blocked' || !connector || !latest) return null
  // Older failures may come from another cause: only the last ones count.
  const own = connector.failures.filter((item) => item.source_key === row.key)
  return {
    title: `Bloque ${connector.enabled > 1 ? `les ${countLabel(connector.enabled, 'cinéma')}` : 'le seul cinéma'} ${connector.label}`,
    cause: describeConnectorFailure(latest),
    // The status of a response says it all; other causes need their detail.
    detail: latest.http_status ? '' : (latest.detail ?? ''),
    times: own
      .map((item) => formatPastRun(Date.parse(item.started_at), props.now))
      .reverse()
      .join(' · '),
    success: connector.lastSuccessAt
      ? formatRunDate(Date.parse(connector.lastSuccessAt))
      : 'aucune',
  }
})
const chart = computed(() => {
  const { showtimes, row } = props
  if (!showtimes) return null
  const days = showtimes.theaters[row.id] ?? Array.from({ length: 28 }, () => 0)
  const total = (values: number[]) =>
    values.reduce((sum, value) => sum + value, 0)
  return {
    days,
    max: Math.max(...days),
    past: total(days.slice(0, PAST_BAR_DAYS)),
    upcoming: total(days.slice(PAST_BAR_DAYS)),
    from: shortSourceDate(showtimes.from),
    through: shortSourceDate(showtimes.through),
  }
})
const others = computed(() =>
  props.neighbours.filter((item) => item.id !== props.row.id),
)
const changed = computed(() => {
  const { state, changedAt } = props.row
  if (!changedAt) return null
  const label =
    state === 'new' ? 'Ajouté' : props.row.enabled ? 'Activé' : 'Désactivé'
  return { label, date: longSourceDate(parisDate(changedAt)) }
})
const link =
  'inline-flex items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary max-xl:min-h-11'
const arrow =
  'grid size-11 place-items-center border-2 border-ink bg-surface not-first:-ml-0.5 focus-visible:z-1 enabled:hover:bg-highlight disabled:text-line-hover xl:size-[34px]'
const term = 'text-[#5f5f68]'
</script>

<template>
  <section class="flex min-h-0 flex-1 flex-col" :aria-label="row.name">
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
        <h2
          class="line-clamp-2 editorial-heading text-lg leading-[1.15] [overflow-wrap:anywhere]"
          :title="row.name"
        >
          {{ row.name }}
        </h2>
        <p class="mt-0.5 truncate font-mono text-xs font-bold">
          {{ row.city }}
        </p>
      </div>
      <div class="ml-auto flex shrink-0">
        <button
          type="button"
          :class="arrow"
          aria-label="Cinéma précédent"
          :disabled="position.first"
          @click="emit('step', -1)"
        >
          <ChevronUp :size="16" stroke-width="2.25" aria-hidden="true" />
        </button>
        <button
          type="button"
          :class="arrow"
          aria-label="Cinéma suivant"
          :disabled="position.last"
          @click="emit('step', 1)"
        >
          <ChevronDown :size="16" stroke-width="2.25" aria-hidden="true" />
        </button>
      </div>
    </header>

    <div
      class="min-h-0 flex-1 divide-y divide-line-hover overflow-y-auto text-[13px]"
    >
      <button
        v-if="selectedCount"
        type="button"
        class="flex min-h-9 w-full items-center gap-1.5 bg-[#dde7db] px-3.5 font-mono text-xs font-bold hover:bg-highlight"
        @click="emit('back')"
      >
        <ArrowLeft :size="14" aria-hidden="true" />
        {{ countLabel(selectedCount, 'sélectionné') }}
      </button>
      <div
        v-if="failure"
        class="border-b-2 border-b-primary bg-primary-soft px-3.5 py-[13px]"
      >
        <p class="text-base font-extrabold tracking-[-0.02em] text-primary">
          {{ failure.title }}
        </p>
        <p class="mt-1.5 font-mono text-xs [overflow-wrap:anywhere]">
          {{ failure.cause }}
        </p>
        <p
          v-if="failure.detail"
          class="font-mono text-xs text-[#5f5f68] [overflow-wrap:anywhere]"
        >
          {{ failure.detail }}
        </p>
        <p class="font-mono text-xs">{{ failure.times }}</p>
        <p class="mt-1.5 font-mono text-xs">
          Dernière réussite {{ failure.success }}
        </p>
      </div>
      <p
        v-else-if="headline"
        class="px-3.5 py-[13px] text-base font-extrabold tracking-[-0.02em]"
      >
        {{ headline }}
      </p>

      <div v-if="chart" class="px-3.5 py-[13px]">
        <div
          class="mb-2 flex justify-between font-mono text-[11.5px] font-bold"
        >
          <h3>Séances par jour</h3>
          <span>max {{ formatCount(chart.max) }}</span>
        </div>
        <AdminSyncSourceBars
          class="h-24 w-full"
          :days="chart.days"
          :width="400"
          :height="96"
          :gap="3"
        />
        <div class="mt-[5px] grid grid-cols-2 font-mono text-[11.5px]">
          <span class="flex justify-between pr-2">
            {{ chart.from }}
            <b
              ><span class="sr-only">14 jours passés : </span>
              {{ formatCount(chart.past) }}</b
            >
          </span>
          <span class="flex justify-between pl-2">
            <b
              ><span class="sr-only">14 jours à venir : </span>
              {{ formatCount(chart.upcoming) }}</b
            >
            {{ chart.through }}
          </span>
        </div>
      </div>

      <dl
        class="grid grid-cols-[118px_minmax(0,1fr)] gap-x-2.5 gap-y-1.5 px-3.5 py-[13px] [&_dd]:[overflow-wrap:anywhere]"
      >
        <dt :class="term">À venir</dt>
        <dd>
          <b>{{ formatCount(row.upcoming) }}</b>
          <template v-if="row.lastDate">
            jusqu’au {{ longSourceDate(row.lastDate) }}</template
          >
        </dd>
        <dt :class="term">Dernière séance</dt>
        <dd>{{ longSourceDate(row.lastPastDate) }}</dd>
        <dt :class="term">Connecteur</dt>
        <dd>
          <b>{{ row.connector }}</b>
          {{ ' ' }}<span class="font-mono text-xs">{{ row.key }}</span>
        </dd>
        <template v-if="connector">
          <dt :class="term">Synchronisé</dt>
          <dd>
            {{
              connector.lastSuccessAt
                ? formatRunDate(Date.parse(connector.lastSuccessAt))
                : '—'
            }}
          </dd>
          <dt :class="term">CNC</dt>
          <dd class="font-mono text-xs leading-[18px]">
            {{ row.cncId || '—' }}
          </dd>
        </template>
        <dt :class="term">Adresse</dt>
        <dd>{{ row.address || '—' }}</dd>
        <template v-if="changed">
          <dt :class="term">{{ changed.label }}</dt>
          <dd>{{ changed.date }}</dd>
        </template>
      </dl>

      <div class="px-3.5 py-[13px]">
        <h3 class="mb-2 font-mono text-[11.5px] font-bold">
          Autres cinémas de la ville
        </h3>
        <ul v-if="others.length">
          <li
            v-for="item in others.slice(0, MAX_NEIGHBOURS)"
            :key="item.id"
            class="flex items-baseline gap-2 py-[3px]"
          >
            <span class="min-w-0 truncate font-bold" :title="item.name">{{
              item.name
            }}</span>
            <span class="shrink-0" :class="term">{{ item.connector }}</span>
            <span class="ml-auto font-mono text-xs">{{
              formatCount(item.upcoming)
            }}</span>
          </li>
        </ul>
        <p v-else :class="term">Aucun</p>
        <button
          v-if="others.length > MAX_NEIGHBOURS"
          type="button"
          :class="link"
          class="mt-1.5"
          @click="emit('city')"
        >
          Voir les {{ others.length }}
        </button>
      </div>

      <nav
        class="flex flex-wrap gap-x-5 gap-y-2.5 px-3.5 py-[13px] max-xl:gap-y-0"
        aria-label="Liens"
      >
        <NuxtLink v-if="row.published" :to="`/cinema/${row.id}`" :class="link">
          Page publique
          <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
        </NuxtLink>
        <a
          v-if="row.website"
          :href="row.website"
          target="_blank"
          rel="noopener noreferrer"
          :class="link"
        >
          {{ row.site && row.site.length <= 30 ? row.site : 'Site' }}
          <span class="sr-only">(nouvel onglet)</span>
          <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
        </a>
        <template v-if="row.published">
          <NuxtLink
            :to="{ path: '/admin/cinemas', query: { cinema: row.id } }"
            :class="link"
          >
            Photo
            <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
          </NuxtLink>
          <NuxtLink
            :to="{ path: '/admin/theater-locations', query: { cinema: row.id } }"
            :class="link"
          >
            Localisation
            <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
          </NuxtLink>
        </template>
        <NuxtLink v-if="failure" to="/admin/sync" :class="link">
          Journal
          <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
        </NuxtLink>
      </nav>
    </div>

    <footer
      v-if="row.state !== 'chain'"
      class="flex shrink-0 gap-2.5 border-t-2 border-ink bg-canvas px-3.5 py-3 xl:[&>button]:h-[38px] xl:[&>button]:min-h-0 xl:[&>button]:py-0"
    >
      <template v-if="!row.enabled">
        <button
          type="button"
          class="editorial-button-outline flex-auto px-3 whitespace-nowrap"
          :disabled="busy"
          @click="emit('enable', false)"
        >
          <Power :size="16" aria-hidden="true" />
          Activer
        </button>
        <button
          type="button"
          class="editorial-button flex-auto grow-2 px-3 whitespace-nowrap"
          :disabled="busy"
          @click="emit('enable', true)"
        >
          <RefreshCw :size="16" aria-hidden="true" />
          Activer et synchroniser
        </button>
      </template>
      <template v-else>
        <button
          v-if="failure"
          type="button"
          class="editorial-button-outline flex-auto px-3 whitespace-nowrap"
          :disabled="busy"
          @click="emit('relaunch')"
        >
          <RefreshCw :size="16" aria-hidden="true" />
          Relancer
        </button>
        <!-- Without an enabled cinema, a connector has nothing to relaunch. -->
        <button
          v-if="failure && connector && connector.enabled > 1"
          type="button"
          class="editorial-button-danger flex-auto grow-2 px-3 whitespace-nowrap"
          :disabled="busy"
          @click="emit('disable', true)"
        >
          <PowerOff :size="16" aria-hidden="true" />
          Désactiver et relancer
        </button>
        <button
          v-else
          type="button"
          class="editorial-button-danger flex-auto px-3 whitespace-nowrap"
          :disabled="busy"
          @click="emit('disable', false)"
        >
          <PowerOff :size="16" aria-hidden="true" />
          Désactiver
        </button>
      </template>
    </footer>
  </section>
</template>
