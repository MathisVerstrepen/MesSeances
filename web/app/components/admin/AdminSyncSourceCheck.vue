<script setup lang="ts">
import { Check, Minus } from '@lucide/vue'

defineProps<{ checked: boolean | 'mixed' }>()
</script>

<template>
  <span
    class="grid size-[15px] shrink-0 place-items-center border-2 border-ink"
    :class="checked === false ? 'bg-surface' : 'bg-ink text-white'"
    aria-hidden="true"
  >
    <Check v-if="checked === true" :size="11" stroke-width="4" />
    <Minus v-else-if="checked" :size="11" stroke-width="4" />
  </span>
</template>
