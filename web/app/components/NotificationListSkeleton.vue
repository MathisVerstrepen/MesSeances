<script setup lang="ts">
withDefaults(defineProps<{ count?: number; compact?: boolean }>(), {
  count: 3,
  compact: false,
})
</script>

<template>
  <div :class="compact ? 'divide-y divide-ink/10' : 'space-y-1'">
    <div
      v-for="item in count"
      :key="item"
      class="flex min-h-16 items-start gap-3 py-3 pr-3 pl-7"
    >
      <div
        class="skeleton shrink-0 border-2 border-ink/20"
        :class="compact ? 'h-[3.375rem] w-9' : 'h-[4.5rem] w-12'"
      />
      <div class="min-w-0 flex-1 space-y-2 pt-0.5">
        <div v-if="!compact" class="skeleton h-2.5 w-28" />
        <div class="skeleton h-3.5 w-11/12" />
        <div class="skeleton h-3 w-2/3" />
      </div>
    </div>
  </div>
</template>
