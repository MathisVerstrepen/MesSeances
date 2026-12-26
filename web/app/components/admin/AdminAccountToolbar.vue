<script setup lang="ts">
import { Search, X } from '@lucide/vue'
import type {
  AdminAccountMethod,
  AdminAccountView,
} from '~/utils/adminAccounts'

const props = defineProps<{
  search: string
  counts: Readonly<Record<AdminAccountView, number>>
  /** Some accounts are not loaded yet: the counts are minimums. */
  partial: boolean
}>()
const emit = defineEmits<{ search: [value: string]; submit: [] }>()
const view = defineModel<AdminAccountView>('view', { required: true })
const method = defineModel<AdminAccountMethod>('method', { required: true })
const field = useTemplateRef<HTMLInputElement>('field')

const numberFormatter = new Intl.NumberFormat('fr-FR')
const views = computed(() =>
  (
    [
      ['all', 'Tous'],
      ['week', '7 jours'],
      ['incomplete', 'Incomplets'],
    ] as const
  ).map(([value, label]) => ({
    value,
    label,
    count: `${numberFormatter.format(props.counts[value])}${props.partial ? '+' : ''}`,
  })),
)
const methods = [
  { value: 'all', label: 'Toute connexion' },
  { value: 'password', label: 'Mot de passe' },
  { value: 'google', label: 'Google' },
] as const satisfies readonly { value: AdminAccountMethod; label: string }[]

function focusSearch() {
  field.value?.focus()
  field.value?.select()
}

function clearSearch() {
  emit('search', '')
  field.value?.focus()
}

function readInput(event: Event) {
  if (event.target instanceof HTMLInputElement)
    emit('search', event.target.value)
}

defineExpose({ focusSearch })
</script>

<template>
  <div class="flex flex-wrap gap-3 min-[100rem]:gap-4">
    <!-- No name, history or remote spell check: the address looked for stays
    in this page. -->
    <div class="relative min-w-0 flex-[1_1_100%] lg:min-w-50 lg:flex-1">
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-[13px] -translate-y-1/2"
        aria-hidden="true"
      />
      <input
        ref="field"
        :value="search"
        type="text"
        inputmode="email"
        enterkeyhint="search"
        placeholder="Adresse ou pseudo"
        aria-label="Adresse ou pseudo"
        aria-keyshortcuts="/"
        autocomplete="off"
        autocapitalize="off"
        autocorrect="off"
        spellcheck="false"
        class="editorial-field h-11 px-10 text-base"
        @input="readInput"
        @keydown.esc.prevent="emit('search', '')"
        @keydown.enter.prevent="emit('submit')"
      >
      <button
        v-if="search"
        type="button"
        class="absolute top-0 right-0 grid size-11 cursor-pointer place-items-center hover:text-primary"
        aria-label="Effacer la recherche"
        @click="clearSearch"
      >
        <X :size="16" aria-hidden="true" />
      </button>
    </div>
    <AdminAccountSegments
      v-model="view"
      label="Comptes"
      class="max-sm:w-full"
      :options="views"
    />
    <!-- Only hidden on phones while it filters nothing. -->
    <AdminAccountSegments
      v-model="method"
      label="Connexion"
      :class="method === 'all' ? 'max-md:hidden' : 'max-sm:w-full'"
      :options="methods"
    />
  </div>
</template>
