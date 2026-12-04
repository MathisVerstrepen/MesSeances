<script setup lang="ts" generic="T extends string">
// Account page sub-tabs. Ids are `${id}-tab-${key}`; each panel must use
// `${id}-panel-${key}` and be labelled by its tab.
const props = defineProps<{
  id: string
  label: string
  selected: T
  tabs: readonly { key: T; label: string; count?: number | null }[]
}>()
const emit = defineEmits<{ select: [key: T] }>()

function select(key: T) {
  if (key !== props.selected) emit('select', key)
}
function keys(event: KeyboardEvent) {
  const step =
    event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
  if (!step) return
  event.preventDefault()
  const index = props.tabs.findIndex((tab) => tab.key === props.selected)
  const next = props.tabs.at((index + step) % props.tabs.length)
  if (!next) return
  select(next.key)
  void nextTick(() =>
    document.getElementById(`${props.id}-tab-${next.key}`)?.focus(),
  )
}
</script>

<template>
  <div
    role="tablist"
    :aria-label="label"
    class="mb-8 flex border-b-2 border-ink"
    @keydown="keys"
  >
    <button
      v-for="tab in tabs"
      :id="`${id}-tab-${tab.key}`"
      :key="tab.key"
      type="button"
      role="tab"
      :aria-controls="`${id}-panel-${tab.key}`"
      :aria-selected="tab.key === selected"
      :tabindex="tab.key === selected ? 0 : -1"
      class="-mb-0.5 min-h-12 border-2 border-b-0 px-4 font-mono text-[0.72rem] font-extrabold uppercase tracking-[0.06em]"
      :class="tab.key === selected ? 'border-ink bg-surface' : 'border-transparent text-muted hover:text-ink'"
      @click="select(tab.key)"
    >
      {{ tab.label
      }}<span v-if="tab.count !== undefined && tab.count !== null">
        ({{ tab.count }})</span
      >
    </button>
  </div>
</template>
