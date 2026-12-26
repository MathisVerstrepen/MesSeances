<script setup lang="ts">
import { formatCount } from '~/utils/adminTmdbReview'
import {
  shortSourceDate,
  type AdminSyncSourceRow,
} from '~/utils/adminSyncSources'

const props = defineProps<{
  row: AdminSyncSourceRow
  /** Published cinemas of the city, only given to the cinemas to enable. */
  published: readonly AdminSyncSourceRow[] | null
  days: readonly number[] | undefined
  today: string
  checked: boolean
  current: boolean
  separated: boolean
}>()
const neighbours = computed(
  () => props.published?.filter((item) => item.id !== props.row.id) ?? null,
)
const emit = defineEmits<{ open: []; check: []; focused: [] }>()
</script>

<template>
  <div
    role="row"
    :data-source-id="row.id"
    :aria-label="`${row.name}, ${row.city}`"
    :aria-selected="row.state === 'chain' ? undefined : checked"
    :aria-current="current || undefined"
    :tabindex="current ? 0 : -1"
    class="grid h-[58px] cursor-pointer scroll-my-9 grid-cols-[minmax(0,1fr)_auto] grid-rows-[21px_20px] content-center items-center gap-x-2 gap-y-0.5 border-b border-line px-2.5 text-[13px] [contain-intrinsic-size:auto_58px] [content-visibility:auto] focus-visible:-outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent focus-visible:ring-0 @min-[680px]/sources:h-[27px] @min-[680px]/sources:grid-cols-(--source-cols) @min-[680px]/sources:grid-rows-1 @min-[680px]/sources:gap-0 @min-[680px]/sources:px-0 @min-[680px]/sources:[contain-intrinsic-size:auto_27px]"
    :class="[
      checked || current
        ? '@min-[680px]/sources:bg-[#dde7db]'
        : 'hover:bg-accent-soft',
      current ? '@min-[680px]/sources:shadow-[inset_4px_0_0_var(--color-ink)]' : '',
      separated ? 'border-b-2 border-b-ink @min-[680px]/sources:h-7' : '',
    ]"
    @click="emit('open')"
    @focus="emit('focused')"
  >
    <span
      role="gridcell"
      class="hidden h-full place-items-center @min-[680px]/sources:grid"
      @click="row.state === 'chain' || ($event.stopPropagation(), emit('check'))"
    >
      <span
        v-if="row.state !== 'chain'"
        role="checkbox"
        :aria-checked="checked"
        :aria-label="`Sélectionner ${row.name}, ${row.city}`"
      >
        <AdminSyncSourceCheck :checked="checked" />
      </span>
    </span>
    <span
      role="gridcell"
      class="truncate text-sm font-bold @min-[680px]/sources:px-[9px] @min-[680px]/sources:text-[13px]"
      :title="row.name"
      >{{
        row.name
      }}</span
    >
    <span
      role="gridcell"
      class="col-start-1 row-start-2 truncate text-[#5f5f68] @min-[680px]/sources:col-auto @min-[680px]/sources:row-auto @min-[680px]/sources:px-[9px] @min-[680px]/sources:text-ink"
      :title="row.city"
      >{{
        row.city
      }}</span
    >
    <span
      role="gridcell"
      class="truncate @min-[680px]/sources:block @min-[680px]/sources:px-[9px]"
      :class="neighbours ? 'text-right text-[#5f5f68] col-start-2 row-start-2 @min-[680px]/sources:col-auto @min-[680px]/sources:row-auto @min-[680px]/sources:text-left @min-[680px]/sources:text-ink' : 'hidden'"
      >{{
        row.connector
      }}</span
    >
    <template v-if="neighbours">
      <span
        role="gridcell"
        class="hidden truncate px-[9px] text-[#5f5f68] @min-[680px]/sources:block"
        :title="row.site"
        >{{
          row.site || '—'
        }}</span
      >
      <span
        role="gridcell"
        class="hidden truncate px-[9px] @min-[680px]/sources:block"
        :title="neighbours.map((item) => `${item.name} (${item.connector})`).join('\n')"
      >
        <template v-for="(item, index) in neighbours" :key="item.id"
          >{{ index ? ' · ' : '' }}{{ item.name }}
          <span class="text-[#5f5f68]">{{ item.connector }}</span></template
        >
        <span v-if="!neighbours.length" class="text-[#5f5f68]">—</span>
      </span>
    </template>
    <template v-else>
      <span
        role="gridcell"
        class="col-start-2 row-start-2 min-w-0 justify-self-end @min-[680px]/sources:col-auto @min-[680px]/sources:row-auto @min-[680px]/sources:justify-self-stretch @min-[680px]/sources:px-[9px]"
      >
        <AdminSyncSourceState :state="row.state" :label="row.stateLabel" />
      </span>
      <span
        role="gridcell"
        class="hidden px-[9px] @min-[920px]/sources:block"
        aria-label="Séances par jour"
      >
        <AdminSyncSourceBars
          v-if="days"
          class="h-5 w-full"
          :days="days"
          :width="172"
          :height="20"
          :gap="1"
        />
      </span>
      <span
        role="gridcell"
        class="col-start-2 row-start-1 text-right font-mono text-[13px] tabular-nums @min-[680px]/sources:col-auto @min-[680px]/sources:row-auto @min-[680px]/sources:px-[9px] @min-[680px]/sources:text-xs"
        :class="{ 'font-bold': !row.upcoming }"
        >{{
          formatCount(row.upcoming)
        }}</span
      >
      <span
        role="gridcell"
        class="hidden px-[9px] text-right font-mono text-xs @min-[1340px]/sources:block"
        >{{
          shortSourceDate(row.lastDate, today)
        }}</span
      >
    </template>
  </div>
</template>
