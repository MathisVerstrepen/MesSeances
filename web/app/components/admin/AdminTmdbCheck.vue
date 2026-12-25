<script setup lang="ts">
// Checkbox or radio in the editorial style: square ink box, or ink dot.
defineOptions({ inheritAttrs: false })
defineProps<{ type: 'checkbox' | 'radio'; checked: boolean }>()
</script>

<template>
  <span class="relative inline-grid size-[17px] shrink-0 place-items-center">
    <input
      v-bind="$attrs"
      :type="type"
      :checked="checked"
      class="peer size-full cursor-pointer appearance-none border-2 border-ink bg-surface disabled:cursor-not-allowed disabled:opacity-40"
      :class="type === 'radio' ? 'rounded-full' : 'checked:bg-ink'"
    >
    <span
      v-if="type === 'radio'"
      class="pointer-events-none absolute hidden size-[9px] rounded-full bg-ink peer-checked:block"
      aria-hidden="true"
    />
    <svg
      v-else
      viewBox="0 0 12 12"
      class="pointer-events-none absolute hidden size-3 fill-none stroke-white stroke-2 peer-checked:block"
      aria-hidden="true"
    >
      <path d="M2 6.5 4.8 9 10 3.2" />
    </svg>
  </span>
</template>
