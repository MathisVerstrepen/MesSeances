<script setup lang="ts" generic="T extends string">
import { formatCount } from '~/utils/adminTmdbReview'

// Joined buttons filtering a list, each with what it would show.
defineProps<{
  label: string
  options: ReadonlyArray<{
    value: T
    label: string
    /** End of the label, dropped where the list is narrow. */
    detail?: string
    count: number
  }>
}>()
const value = defineModel<T>({ required: true })

function choose(option: T, event: MouseEvent) {
  value.value = option
  // Chosen with the pointer: the next Enter is for the page, not this button.
  if (event.detail && event.currentTarget instanceof HTMLElement)
    event.currentTarget.blur()
}
</script>

<template>
  <div
    role="group"
    :aria-label="label"
    class="flex border-2 border-ink bg-surface font-mono text-[11.5px] font-bold"
  >
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      :aria-pressed="value === option.value"
      class="min-h-10 flex-auto cursor-pointer border-l-2 border-ink px-1 whitespace-nowrap transition-colors first:border-l-0 hover:bg-highlight/40 aria-pressed:bg-highlight focus-visible:ring-inset focus-visible:ring-offset-0 lg:min-h-[30px]"
      @click="choose(option.value, $event)"
    >
      {{ option.label
      }}<span v-if="option.detail" class="hidden min-[100rem]:inline">{{
        ` ${option.detail}`
      }}</span>
      {{ formatCount(option.count) }}
    </button>
    <slot />
  </div>
</template>
