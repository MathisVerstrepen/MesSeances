<script setup lang="ts" generic="Value extends string">
import type { Provider } from '~/types/api'

// The choices of one filter: radio buttons, or checkboxes when several apply.
const props = defineProps<{
  name: string
  legend: string
  options: readonly {
    value: Value
    label: string
    count?: number
    /** Set on cinemas, to show their logo. */
    provider?: Provider
  }[]
  selected: readonly Value[]
  multiple?: boolean
}>()
const emit = defineEmits<{ select: [values: Value[]] }>()

const search = ref('')
const normalize = (text: string) =>
  text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
const visible = computed(() =>
  props.options.filter((option) =>
    normalize(option.label).includes(normalize(search.value.trim())),
  ),
)

function choose(value: Value) {
  if (!props.multiple) emit('select', [value])
  else
    emit(
      'select',
      props.selected.includes(value)
        ? props.selected.filter((item) => item !== value)
        : [...props.selected, value],
    )
}
</script>

<template>
  <fieldset class="min-w-0">
    <legend class="sr-only">{{ legend }}</legend>
    <div
      v-if="multiple && options.length > 12"
      class="border-b-2 border-ink p-2"
    >
      <input
        v-model="search"
        type="search"
        :aria-label="`Chercher parmi : ${legend}`"
        placeholder="Chercher un cinéma"
        class="h-11 w-full border-2 border-ink bg-surface px-2.5 text-base font-semibold sm:text-sm"
      >
    </div>
    <button
      v-if="multiple && selected.length"
      type="button"
      class="min-h-11 w-full border-b border-[#d4d4d8] px-3 text-left text-sm font-extrabold underline underline-offset-4 hover:bg-[#fff3c4]"
      @click="emit('select', [])"
    >
      Tous les cinémas
    </button>
    <label
      v-for="option in visible"
      :key="option.value"
      class="flex min-h-11 cursor-pointer items-center gap-2.5 px-3 text-sm font-bold hover:bg-[#fff3c4] has-focus-visible:outline-3 has-focus-visible:-outline-offset-3 has-focus-visible:outline-accent"
      :class="selected.includes(option.value) ? 'bg-[#fff3c4]' : undefined"
    >
      <input
        :type="multiple ? 'checkbox' : 'radio'"
        :name="name"
        :value="option.value"
        :checked="selected.includes(option.value)"
        class="size-4 shrink-0 accent-ink"
        @change="choose(option.value)"
      >
      <TheaterName
        v-if="option.provider"
        :name="option.label"
        :provider="option.provider"
        :theater-id="option.value"
        class="grow"
      />
      <span v-else class="grow">{{ option.label }}</span>
      <small v-if="option.count !== undefined" class="text-xs text-muted">{{
        option.count
      }}</small>
    </label>
    <p v-if="!visible.length" class="p-3 text-sm font-bold text-muted">
      Aucun cinéma trouvé.
    </p>
  </fieldset>
</template>
