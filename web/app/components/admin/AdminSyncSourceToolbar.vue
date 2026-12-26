<script setup lang="ts">
import { Search } from '@lucide/vue'
import { formatCount } from '~/utils/adminTmdbReview'
import {
  matchesAdminSyncSourceTab,
  type AdminSyncSourceRow,
  type AdminSyncSourceTab,
} from '~/utils/adminSyncSources'

const props = defineProps<{ rows: readonly AdminSyncSourceRow[] }>()
const emit = defineEmits<{ leave: [] }>()
const tab = defineModel<AdminSyncSourceTab>('tab', { required: true })
const search = defineModel<string>('search', { required: true })
const searchInput = useTemplateRef<HTMLInputElement>('searchInput')

const tabs = computed(() =>
  (
    [
      { value: 'all', label: 'Tous', alert: '' },
      { value: 'failed', label: 'En échec', alert: 'bg-primary text-white' },
      { value: 'new', label: 'À activer', alert: 'bg-accent text-white' },
      {
        value: 'silent',
        label: 'Sans séance',
        alert: 'bg-amber-200 text-ink',
      },
      { value: 'disabled', label: 'Désactivés', alert: '' },
    ] satisfies { value: AdminSyncSourceTab; label: string; alert: string }[]
  ).map((item) => ({
    ...item,
    count: props.rows.filter((row) =>
      matchesAdminSyncSourceTab(row, item.value),
    ).length,
  })),
)

defineExpose({ focusSearch: () => searchInput.value?.select() })
</script>

<template>
  <div class="max-lg:contents lg:flex lg:items-center lg:gap-3.5">
    <div
      class="-mr-4 flex overflow-x-auto p-0.5 [scrollbar-width:none] max-lg:order-3 max-lg:mt-2 max-lg:-ml-0.5 max-lg:shrink-0 sm:mr-0 lg:-m-0.5 lg:shrink-0"
      role="group"
      aria-label="État"
    >
      <button
        v-for="item in tabs"
        :key="item.value"
        type="button"
        class="flex h-11 shrink-0 items-center gap-[7px] border-2 border-ink px-[11px] font-mono text-xs font-bold whitespace-nowrap not-first:-ml-0.5 focus-visible:z-1 lg:h-[38px]"
        :class="
          tab === item.value ? 'bg-ink text-white' : 'bg-surface hover:bg-highlight/50'
        "
        :aria-pressed="tab === item.value"
        @click="tab = item.value"
      >
        {{ item.label }}
        <span
          :class="item.alert && item.count ? ['px-[5px]', item.alert] : 'font-normal'"
          >{{
            formatCount(item.count)
          }}</span
        >
      </button>
    </div>
    <label
      class="relative max-lg:order-1 max-lg:mt-2.5 lg:min-w-40 lg:flex-1 min-[100rem]:max-w-[520px]"
    >
      <span class="sr-only">Rechercher un cinéma</span>
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2"
        aria-hidden="true"
      />
      <input
        ref="searchInput"
        v-model="search"
        type="search"
        placeholder="Cinéma, ville, identifiant ou n° CNC"
        class="h-11 w-full border-2 border-ink bg-surface pr-2.5 pl-[34px] text-base placeholder:text-muted sm:text-[13px] lg:h-[38px]"
        @keydown.enter.prevent="emit('leave')"
        @keydown.esc="search || emit('leave')"
      >
    </label>
    <slot />
  </div>
</template>
