<script setup lang="ts">
import type { AdminSyncSourceState } from '~/utils/adminSyncSources'

const props = defineProps<{ state: AdminSyncSourceState; label: string }>()
const tone = computed(() => {
  if (props.state === 'blocked') return 'bg-primary px-[5px] text-white'
  if (props.state === 'new') return 'bg-accent px-[5px] text-white'
  if (props.state === 'silent') return 'bg-amber-200 px-[5px]'
  if (props.state === 'disabled') return 'bg-line px-[5px]'
  return 'font-normal text-[#5f5f68]'
})
</script>

<template>
  <span
    v-if="label"
    class="inline-block max-w-full truncate align-middle font-mono text-[11.5px] leading-[17px] font-bold"
    :class="tone"
    >{{
      label
    }}</span
  >
</template>
