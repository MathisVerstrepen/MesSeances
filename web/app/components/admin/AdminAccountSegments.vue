<script setup lang="ts" generic="Value extends string">
// Buttons side by side, one of them pressed: the filters of the accounts.
defineProps<{
  label: string
  options: readonly { value: Value; label: string; count?: string }[]
}>()
const selected = defineModel<Value>({ required: true })
</script>

<template>
  <div role="group" :aria-label="label" class="flex">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      class="-ml-0.5 flex h-11 flex-1 cursor-pointer items-center justify-center gap-2 border-2 border-ink px-1.5 font-mono text-[13px] font-bold whitespace-nowrap transition-colors first:ml-0 focus-visible:z-1 sm:px-[11px] min-[100rem]:px-3.5"
      :class="
        selected === option.value
          ? 'bg-ink text-white'
          : 'bg-surface hover:bg-highlight'
      "
      :aria-pressed="selected === option.value"
      @click="selected = option.value"
    >
      {{ option.label }}
      <span v-if="option.count" class="font-normal tabular-nums">{{
        option.count
      }}</span>
    </button>
  </div>
</template>
