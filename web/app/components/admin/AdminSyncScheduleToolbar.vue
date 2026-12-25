<script setup lang="ts">
import { Plus, Search } from '@lucide/vue'
import {
  matchesScheduleFilter,
  runsOnWeekday,
  type AdminSyncScheduleFilter,
  type AdminSyncScheduleRow,
} from '~/utils/adminSyncSchedulePlan'
import { ADMIN_SYNC_WEEKDAYS } from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  rows: readonly AdminSyncScheduleRow[]
  unscheduledCount: number
  saving: boolean
}>()
const emit = defineEmits<{ add: [] }>()
const filter = defineModel<AdminSyncScheduleFilter>('filter', {
  required: true,
})
const weekday = defineModel<number | null>('weekday', { required: true })
const search = defineModel<string>('search', { required: true })
const searchInput = useTemplateRef<HTMLInputElement>('searchInput')

const filters = computed(() => {
  const count = (value: AdminSyncScheduleFilter) =>
    props.rows.filter((row) => matchesScheduleFilter(row, value)).length
  return [
    { value: 'all', label: 'Toutes', count: count('all'), alert: '' },
    {
      value: 'failed',
      label: 'Échec',
      count: count('failed'),
      alert: 'bg-primary text-white',
    },
    {
      value: 'overlap',
      label: 'Marge négative',
      count: count('overlap'),
      alert: 'bg-amber-200 text-ink',
    },
    {
      value: 'disabled',
      label: 'Désactivées',
      count: count('disabled'),
      alert: '',
    },
    {
      value: 'unscheduled',
      label: 'Sans planification',
      count: props.unscheduledCount,
      alert: '',
    },
  ] satisfies {
    value: AdminSyncScheduleFilter
    label: string
    count: number
    alert: string
  }[]
})
const days = computed(() => [
  { value: null, short: 'Semaine', label: 'Toute la semaine', count: null },
  ...ADMIN_SYNC_WEEKDAYS.map((day, index) => ({
    value: index,
    short: day.short,
    label: day.label,
    count: props.rows.filter((row) => runsOnWeekday(row, index)).length,
  })),
])
const segment =
  'flex h-11 shrink-0 items-center gap-1.5 border-2 border-ink px-2.5 font-mono text-xs font-bold whitespace-nowrap hover:bg-highlight/50 not-first:-ml-0.5 focus-visible:z-1 lg:h-9'

defineExpose({ focusSearch: () => searchInput.value?.focus() })
</script>

<template>
  <div class="flex flex-col gap-2 lg:flex-row lg:flex-wrap lg:gap-x-4">
    <div
      class="-mr-4 flex overflow-x-auto p-0.5 [scrollbar-width:none] sm:mr-0 lg:-m-0.5"
      role="group"
      aria-label="Filtrer"
    >
      <button
        v-for="item in filters"
        :key="item.value"
        type="button"
        :class="[segment, filter === item.value ? 'bg-highlight' : 'bg-surface']"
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
    <div
      class="-mr-4 flex overflow-x-auto p-0.5 [scrollbar-width:none] sm:mr-0 lg:-m-0.5"
      role="group"
      aria-label="Jour"
    >
      <button
        v-for="day in days"
        :key="day.short"
        type="button"
        :class="[segment, weekday === day.value ? 'bg-highlight' : 'bg-surface']"
        :aria-pressed="weekday === day.value"
        @click="weekday = day.value"
      >
        {{ day.short }}
        <span v-if="day.count !== null" class="font-normal">{{
          day.count
        }}</span>
      </button>
    </div>
    <label class="relative min-w-28 lg:max-w-48 lg:flex-1">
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
    <button
      type="button"
      class="editorial-button-outline -order-1 self-end lg:order-none lg:ml-auto lg:h-9 lg:min-h-0 lg:px-3 lg:py-0"
      :disabled="saving"
      @click="emit('add')"
    >
      <Plus :size="16" aria-hidden="true" />
      Ajouter
    </button>
  </div>
</template>
