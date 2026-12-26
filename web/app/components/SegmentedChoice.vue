<script setup lang="ts" generic="T extends string">
import type { VNode } from 'vue'

// One setting of an account section: its label on the left, its native radio
// group drawn as joined segments on the right.
const props = defineProps<{
  /** Radio group name, unique on the page. */
  name: string
  label: string
  description?: string
  options: ReadonlyArray<{ value: T; label: string; disabled?: boolean }>
  /** Checks nothing while the choice is not known yet. */
  pending?: boolean
}>()
defineSlots<{
  /** Replaces the visible label, which stays the name of the group. */
  label?: () => VNode[]
}>()
const choice = defineModel<T>({ required: true })
const checked = computed({
  get: () => (props.pending ? undefined : choice.value),
  set: (value) => {
    if (value) choice.value = value
  },
})
</script>

<template>
  <fieldset
    class="min-w-0"
    :aria-describedby="description ? `${name}-description` : undefined"
  >
    <legend class="sr-only">{{ label }}</legend>
    <div
      class="grid gap-3 sm:items-center"
      :class="options.length === 4 ? 'sm:grid-cols-[minmax(0,1fr)_20rem] sm:gap-x-8' : 'sm:grid-cols-[minmax(0,1fr)_auto]'"
    >
      <slot v-if="$slots.label" name="label" />
      <span v-else-if="description" class="min-w-0">
        <span aria-hidden="true" class="block font-semibold">{{ label }}</span>
        <span :id="`${name}-description`" class="block text-sm text-muted">{{
          description
        }}</span>
      </span>
      <span v-else aria-hidden="true" class="font-semibold">{{ label }}</span>
      <div
        class="grid divide-x divide-ink border-2 border-ink bg-surface"
        :class="[
          options.length === 4 ? 'grid-cols-4' : 'justify-self-start sm:justify-self-end',
          options.length === 2 ? 'grid-cols-2' : options.length === 3 ? 'grid-cols-3' : undefined
        ]"
      >
        <label
          v-for="option in options"
          :key="option.value"
          class="relative cursor-pointer"
        >
          <input
            v-model="checked"
            type="radio"
            :name="name"
            :value="option.value"
            :disabled="option.disabled"
            class="peer absolute inset-0 z-20 m-0 size-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
          >
          <span
            class="flex min-h-11 min-w-11 items-center justify-center text-sm font-semibold peer-checked:bg-ink peer-checked:text-white peer-focus-visible:relative peer-focus-visible:z-10 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ink peer-disabled:cursor-not-allowed peer-disabled:opacity-55"
            :class="options.length === 4 ? 'px-1' : 'px-3'"
            >{{
              option.label
            }}</span
          >
        </label>
      </div>
    </div>
  </fieldset>
</template>
