<script setup lang="ts">
defineProps<{ checked: boolean; label: string; disabled: boolean }>()
defineEmits<{ toggle: [] }>()
</script>

<template>
  <button
    type="button"
    role="switch"
    class="group/switch grid place-items-center disabled:cursor-not-allowed disabled:opacity-45"
    :aria-checked="checked"
    :aria-label="label"
    :disabled="disabled"
    @click="$emit('toggle')"
  >
    <span
      class="relative block h-5 w-[34px] border-2 border-ink group-enabled/switch:group-hover/switch:border-accent lg:h-4 lg:w-[30px]"
      :class="checked ? 'bg-highlight' : 'bg-surface'"
    >
      <span
        class="absolute top-px size-3.5 lg:size-2.5"
        :class="checked ? 'right-px bg-ink' : 'left-px bg-muted'"
      />
    </span>
  </button>
</template>
