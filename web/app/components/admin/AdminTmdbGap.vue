<script setup lang="ts">
import { runtimeGap } from '~/utils/adminTmdbReview'

// Gap of a runtime from the cinema's; nothing when one of them is unknown.
const props = defineProps<{
  source: number | null | undefined
  runtime: number | null | undefined
}>()
const gap = computed(() => runtimeGap(props.source, props.runtime))
</script>

<template>
  <strong
    v-if="gap"
    class="px-1.5 text-[13px] font-semibold whitespace-nowrap"
    :class="{
      'bg-highlight': gap.level === 'close',
      'border border-line-hover': gap.level === 'near',
      'bg-primary-soft text-primary': gap.level === 'far',
    }"
    ><span v-if="gap.level === 'close'" aria-hidden="true">✓ </span
    ><span class="sr-only">Écart : </span>{{ gap.label }}</strong
  >
</template>
