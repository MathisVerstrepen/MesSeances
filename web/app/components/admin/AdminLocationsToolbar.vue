<script setup lang="ts">
import { Search } from '@lucide/vue'
import type { AdminTheaterPosition, Provider } from '~/types/api'
import {
  cinemaProviderLabels,
  parseCinemaProvider,
} from '~/utils/adminCinemaFilters'
import {
  locationReasonOptions,
  matchesLocationView,
  type AdminLocationReason,
  type AdminLocationView,
} from '~/utils/adminTheaterLocations'

const props = defineProps<{ items: readonly AdminTheaterPosition[] }>()
const view = defineModel<AdminLocationView>('view', { required: true })
const search = defineModel<string>('search', { required: true })
const provider = defineModel<Provider | ''>('provider', { required: true })
const reason = defineModel<AdminLocationReason>('reason', { required: true })
const searchInput = useTemplateRef<HTMLInputElement>('searchInput')

const count = new Intl.NumberFormat('fr-FR')
const views = computed(() =>
  (
    [
      { value: 'todo', label: 'À traiter' },
      { value: 'check', label: 'À vérifier' },
      { value: 'all', label: 'Toutes' },
    ] as const
  ).map((item) => ({
    ...item,
    count: count.format(
      props.items.filter((row) => matchesLocationView(row, item.value)).length,
    ),
  })),
)
const providers = computed(() => {
  const present = new Set(props.items.map((item) => item.provider))
  return Object.entries(cinemaProviderLabels)
    .filter(([value]) => present.has(parseCinemaProvider(value) || 'ugc'))
    .sort(([, left], [, right]) => left.localeCompare(right, 'fr'))
})
const select =
  'h-11 min-w-0 flex-1 border-2 border-ink bg-surface px-2.5 text-sm font-semibold sm:flex-none sm:w-[172px] min-[100rem]:w-[190px]'

defineExpose({ focusSearch: () => searchInput.value?.focus() })
</script>

<template>
  <div class="flex flex-col gap-3 lg:flex-row">
    <label class="relative min-w-0 lg:flex-1">
      <span class="sr-only">Rechercher un cinéma</span>
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
        aria-hidden="true"
      />
      <input
        ref="searchInput"
        v-model="search"
        type="search"
        placeholder="Cinéma, ville, adresse"
        class="h-11 w-full border-2 border-ink bg-surface pr-3 pl-[38px] text-base sm:text-sm"
      >
    </label>
    <div class="flex flex-wrap gap-3">
      <div
        class="flex w-full border-2 border-ink bg-ink gap-0.5 sm:w-auto"
        role="group"
        aria-label="Cinémas affichés"
      >
        <button
          v-for="item in views"
          :key="item.value"
          type="button"
          class="flex h-10 flex-1 items-center justify-center gap-1.5 px-1 font-mono text-xs font-bold whitespace-nowrap min-[22.5rem]:px-2 sm:flex-none sm:px-3"
          :class="view === item.value ? 'bg-ink text-white' : 'bg-surface hover:bg-highlight/50'"
          :aria-pressed="view === item.value"
          @click="view = item.value"
        >
          {{ item.label }}
          <span :class="view === item.value ? 'text-white/70' : 'text-muted'">{{
            item.count
          }}</span>
        </button>
      </div>
      <select v-model="provider" aria-label="Source" :class="select">
        <option value="">Source : toutes</option>
        <option
          v-for="[ value, label ] in providers"
          :key="value"
          :value="value"
        >
          {{ label }}
        </option>
      </select>
      <select
        v-model="reason"
        :aria-label="view === 'all' ? 'Position' : 'Motif'"
        :class="select"
      >
        <option
          v-for="option in locationReasonOptions[view]"
          :key="option.value"
          :value="option.value"
        >
          {{ option.label }}
        </option>
      </select>
    </div>
  </div>
</template>
