<script setup lang="ts">
// Nothing to compare: the list is empty, or its filter leaves nothing.
defineProps<{ text: string }>()
</script>

<template>
  <div class="p-5 max-lg:hidden">
    <EditorialStatePanel semantic="status" size="compact" shadow="small">
      <p class="font-semibold">{{ text }}</p>
    </EditorialStatePanel>
  </div>
</template>
