<script setup lang="ts">
import type { ApiTextPart } from '~/utils/apiText'

defineProps<{ parts: readonly ApiTextPart[] }>()
</script>

<template>
  <template v-for="(part, index) in parts" :key="index">
    <code
      v-if="part.code"
      class="bg-[#f1efe8] px-1 font-mono text-[0.86em] [overflow-wrap:anywhere]"
      >{{
        part.text
      }}</code
    >
    <template v-else>{{ part.text }}</template>
  </template>
</template>
