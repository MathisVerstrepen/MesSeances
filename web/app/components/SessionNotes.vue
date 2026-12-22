<script setup lang="ts">
// The black line of one session: « Avant-première · Équipe du film ». The
// caller places it, as a band along a card or as a small badge.
defineProps<{ names: readonly string[] }>()
</script>

<template>
  <span
    v-if="names.length > 0"
    class="bg-ink font-mono text-[10px] font-black uppercase leading-tight tracking-[0.08em] text-white"
    >{{
      names.join(' · ')
    }}</span
  >
</template>
