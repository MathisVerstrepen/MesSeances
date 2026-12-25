<script setup lang="ts">
import type { HistoryCell } from '~/utils/adminSyncScheduleRuns'

defineProps<{ cells: readonly HistoryCell[] }>()

function cellClass(cell: HistoryCell): string {
  if (cell.tone === 'empty') return 'border-b border-line-hover'
  if (cell.tone === 'failure') return 'bg-primary text-white'
  if (cell.waited)
    return 'border border-amber-800 bg-linear-to-b from-amber-200 from-50% to-highlight to-50%'
  return cell.tone === 'success' ? 'bg-highlight' : 'border border-line-hover'
}
</script>

<template>
  <span class="flex justify-end gap-0.5">
    <span
      v-for="(cell, index) in cells"
      :key="index"
      class="h-3.5 w-[9px] text-center font-mono text-[10px] leading-3.5 font-bold"
      :class="cellClass(cell)"
      :title="cell.title || undefined"
      >{{
        cell.tone === 'failure' ? '×' : ''
      }}</span
    >
  </span>
</template>
