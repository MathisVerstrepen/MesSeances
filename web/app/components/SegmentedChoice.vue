<script setup lang="ts" generic="T extends string">
// One setting of an account section: its label on the left, its native radio
// group drawn as joined segments on the right.
defineProps<{
  /** Radio group name, unique on the page. */
  name: string
  label: string
  description?: string
  options: ReadonlyArray<{ value: T; label: string }>
}>()
const choice = defineModel<T>({ required: true })
</script>

<template>
  <fieldset
    class="min-w-0"
    :aria-describedby="description ? `${name}-description` : undefined"
  >
    <legend class="sr-only">{{ label }}</legend>
    <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
      <span v-if="description" class="min-w-0">
        <span aria-hidden="true" class="block font-semibold">{{ label }}</span>
        <span :id="`${name}-description`" class="block text-sm text-muted">{{
          description
        }}</span>
      </span>
      <span v-else aria-hidden="true" class="font-semibold">{{ label }}</span>
      <div
        class="grid justify-self-start divide-x divide-ink border-2 border-ink bg-surface sm:justify-self-end"
        :class="options.length === 2 ? 'grid-cols-2' : 'grid-cols-3'"
      >
        <label
          v-for="option in options"
          :key="option.value"
          class="relative cursor-pointer"
        >
          <input
            v-model="choice"
            type="radio"
            :name="name"
            :value="option.value"
            class="peer absolute inset-0 z-20 m-0 size-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
          >
          <span
            class="flex min-h-11 min-w-11 items-center justify-center px-3 text-sm font-semibold peer-checked:bg-ink peer-checked:text-white peer-focus-visible:relative peer-focus-visible:z-10 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ink peer-disabled:cursor-not-allowed peer-disabled:opacity-55"
            >{{
              option.label
            }}</span
          >
        </label>
      </div>
    </div>
  </fieldset>
</template>
