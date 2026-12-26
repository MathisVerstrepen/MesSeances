<script setup lang="ts">
import type { AdminSyncTarget, Provider } from '~/types/api'
import type { OverviewRow } from '~/utils/adminSyncOverviewRows'

const props = defineProps<{
  rows: readonly OverviewRow[]
  /** Last row of the problems, underlined when others follow. */
  lastProblem: Provider | null
  openKey: Provider | null
  currentKey: Provider | null
  now: number
  launching: ReadonlySet<AdminSyncTarget>
}>()
const emit = defineEmits<{
  open: [source: Provider]
  launch: [source: Provider]
  focused: [source: Provider]
}>()
const separatedKey = computed(() =>
  props.rows.at(-1)?.key === props.lastProblem ? null : props.lastProblem,
)
const heading = 'px-2 whitespace-nowrap'
</script>

<template>
  <div
    class="@container/sources flex min-w-0 flex-1 flex-col border-2 border-ink bg-surface lg:overflow-y-auto"
  >
    <div
      role="grid"
      aria-label="Sources"
      class="flex flex-[1_0_auto] flex-col [--source-cols:158px_178px_72px_68px_minmax(40px,1fr)_92px_110px] @min-[900px]/sources:[--source-cols:158px_178px_72px_68px_minmax(90px,1fr)_92px_84px_110px] @min-[1126px]/sources:[--source-cols:186px_186px_84px_78px_minmax(120px,1fr)_104px_92px_70px_84px_118px]"
    >
      <div
        role="row"
        class="top-0 z-3 hidden h-[30px] shrink-0 grid-cols-(--source-cols) items-center border-b-2 border-ink bg-highlight font-mono text-[11px] font-bold @min-[800px]/sources:grid lg:sticky"
      >
        <span role="columnheader" :class="heading">Source</span>
        <span role="columnheader" :class="heading">Dernière exécution</span>
        <span role="columnheader" class="text-right" :class="heading"
          >Séances</span
        >
        <span
          role="columnheader"
          class="text-right"
          :class="heading"
          title="Écart avec la même heure, 7 jours plus tôt"
          >J−7</span
        >
        <span role="columnheader" class="truncate px-3">
          7 jours
          <span class="hidden font-normal @min-[1126px]/sources:inline"
            >· gris : semaine d’avant</span
          >
        </span>
        <span role="columnheader" class="text-right" :class="heading"
          >Cinémas</span
        >
        <span
          role="columnheader"
          class="hidden text-right @min-[900px]/sources:block"
          :class="heading"
          aria-label="Nouvelles séances"
          >+ Séances</span
        >
        <span
          role="columnheader"
          class="hidden text-right @min-[1126px]/sources:block"
          :class="heading"
          aria-label="Nouveaux films"
          >+ Films</span
        >
        <span
          role="columnheader"
          class="hidden text-right @min-[1126px]/sources:block"
          :class="heading"
          title="Correspondances TMDB à valider"
          >À valider</span
        >
        <span role="columnheader" aria-label="Relancer" />
      </div>
      <AdminSyncOverviewRow
        v-for="row in rows"
        :key="row.key"
        :row="row"
        :now="now"
        :open="row.key === openKey"
        :current="row.key === currentKey"
        :separated="row.key === separatedKey"
        :launching="launching.has(row.key)"
        @open="emit('open', row.key)"
        @launch="emit('launch', row.key)"
        @focused="emit('focused', row.key)"
      />
    </div>
    <p v-if="!rows.length" class="px-4 py-10 text-center text-sm text-muted">
      Aucune source.
    </p>
  </div>
</template>
