<script setup lang="ts">
// Keyboard shortcut shown on a button; the button names the action by itself.
defineProps<{ label: string }>()
</script>

<template>
  <kbd
    class="hidden min-w-5 border-[1.5px] border-current px-1 text-center font-mono text-[11px] font-bold leading-4 opacity-85 lg:inline-block"
    aria-hidden="true"
    >{{
      label
    }}</kbd
  >
</template>
