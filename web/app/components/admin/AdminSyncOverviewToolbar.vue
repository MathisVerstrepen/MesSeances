<script setup lang="ts">
import { Search } from '@lucide/vue'
import type { AdminSyncSourceOverview } from '~/types/api'
import {
  matchesOverviewFilter,
  type SyncOverviewFilter,
} from '~/utils/adminSyncOverview'

const props = defineProps<{ sources: readonly AdminSyncSourceOverview[] }>()
const filter = defineModel<SyncOverviewFilter>('filter', { required: true })
const search = defineModel<string>('search', { required: true })
const searchInput = useTemplateRef<HTMLInputElement>('searchInput')

const FILTERS = [
  { value: 'all', label: 'Toutes', alert: '' },
  { value: 'failed', label: 'Échec', alert: 'bg-primary text-white' },
  { value: 'attention', label: 'À regarder', alert: 'bg-amber-200 text-ink' },
] as const satisfies {
  value: SyncOverviewFilter
  label: string
  alert: string
}[]
const filters = computed(() =>
  FILTERS.map((item) => ({
    ...item,
    count: props.sources.filter((source) =>
      matchesOverviewFilter(source, item.value),
    ).length,
  })),
)

defineExpose({ focusSearch: () => searchInput.value?.focus() })
</script>

<template>
  <div class="flex flex-col gap-2 lg:flex-row lg:gap-x-4">
    <div class="flex shrink-0" role="group" aria-label="Filtrer">
      <button
        v-for="item in filters"
        :key="item.value"
        type="button"
        class="flex h-11 flex-1 items-center justify-center gap-1.5 border-2 border-ink px-1.5 font-mono text-xs font-bold whitespace-nowrap not-first:-ml-0.5 hover:bg-highlight/50 focus-visible:z-1 sm:flex-none sm:px-2.5 lg:h-9"
        :class="filter === item.value ? 'bg-highlight' : 'bg-surface'"
        :aria-pressed="filter === item.value"
        @click="filter = item.value"
      >
        {{ item.label }}
        <span
          :class="item.alert && item.count ? ['px-1.5', item.alert] : 'font-normal'"
          >{{
            item.count
          }}</span
        >
      </button>
    </div>
    <label class="relative lg:w-[190px] lg:shrink-0">
      <span class="sr-only">Source</span>
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2"
        aria-hidden="true"
      />
      <input
        ref="searchInput"
        v-model="search"
        type="search"
        placeholder="Source"
        class="h-11 w-full border-2 border-ink bg-surface pr-2 pl-8 text-base sm:text-[13px] lg:h-9"
      >
    </label>
    <slot />
  </div>
</template>
