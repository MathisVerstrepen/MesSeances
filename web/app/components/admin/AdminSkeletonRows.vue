<script setup lang="ts">
// Admin loading content for an EditorialStatePanel: a visible label followed
// by placeholder rows shaped like the list being loaded.
withDefaults(
  defineProps<{ label: string; rows?: number; rowClass?: string }>(),
  { rows: 3, rowClass: 'h-8' },
)
</script>

<template>
  <p class="font-semibold text-ink">{{ label }}</p>
  <div class="grid w-full max-w-xl gap-3" aria-hidden="true">
    <div
      v-for="row in rows"
      :key="row"
      class="skeleton border-b border-ink/20"
      :class="rowClass"
    />
  </div>
</template>
