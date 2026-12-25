<script setup lang="ts">
import {
  AlertTriangle,
  ArrowLeft,
  ChevronDown,
  ChevronUp,
  ExternalLink,
} from '@lucide/vue'
import type { AdminMovieField, AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import AdminMoviePosters from './AdminMoviePosters.vue'
import { adminMovieFieldLabels } from '~/utils/adminMovies'

const props = defineProps<{
  item: AdminMovieItem
  drafts: AdminMovieDrafts
  /** Full screen on a phone, with a way back to the list. */
  narrow: boolean
}>()
const emit = defineEmits<{
  back: []
  step: [delta: -1 | 1]
  save: []
  saveNext: []
}>()

const fields = [
  { field: 'title', span: 'col-span-2 lg:col-span-7' },
  { field: 'non_film', span: 'col-span-2 lg:col-span-5' },
  { field: 'runtime_minutes', span: 'lg:col-span-3' },
  { field: 'release_date', span: 'lg:col-span-3' },
  { field: 'trailer_vf_youtube_key', span: 'lg:col-span-3' },
  { field: 'trailer_vo_youtube_key', span: 'lg:col-span-3' },
  { field: 'genres', span: 'col-span-2 lg:col-span-4' },
  { field: 'poster_url', span: 'col-span-2 lg:col-span-4' },
  { field: 'backdrop_url', span: 'col-span-2 lg:col-span-4' },
  { field: 'overview', span: 'col-span-2 lg:col-span-12' },
] satisfies ReadonlyArray<{ field: AdminMovieField; span: string }>

const numberFormatter = new Intl.NumberFormat('fr-FR')
const dateFormatter = new Intl.DateTimeFormat('fr-FR', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'Europe/Paris',
})

const posterPicker = ref<InstanceType<typeof AdminMoviePosters> | null>(null)
const body = ref<HTMLElement | null>(null)
const titleId = useId()
const dirty = computed(() => props.drafts.drafts.has(props.item.id))
const saving = computed(() => props.drafts.pending.has(props.item.id))
const error = computed(() => props.drafts.errors.get(props.item.id))
const conflict = computed(() => props.drafts.conflicts.get(props.item.id))
const conflictFields = computed(() =>
  (conflict.value?.changedFields ?? [])
    .map((field) => adminMovieFieldLabels[field])
    .join(', '),
)
const details = computed(() => {
  const count = props.item.showtime_count
  return [
    `${numberFormatter.format(count)} séance${count > 1 ? 's' : ''}`,
    `ID ${props.item.id}`,
    `Actualisé ${dateFormatter.format(new Date(props.item.updated_at))}`,
  ].join(' · ')
})
// A page out of the programme has no public address.
const publicPath = computed(() =>
  props.item.values.non_film?.startsWith('hidden:')
    ? ''
    : `/film/film-${props.item.id}`,
)

watch(
  () => props.item.id,
  () => body.value?.scrollTo({ top: 0 }),
)

defineExpose({
  pickPoster: (digit: number) => posterPicker.value?.pickDigit(digit),
  /** Name of the field being typed in, if any. */
  focusedField(): string | null {
    const { activeElement } = document
    return activeElement && body.value?.contains(activeElement)
      ? activeElement.getAttribute('data-movie-field')
      : null
  },
  /** Focuses the first invalid field, else the one named. */
  focusField(field: string) {
    const target =
      body.value?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
      body.value?.querySelector<HTMLElement>(`[data-movie-field="${field}"]`)
    target?.focus()
  },
})
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col border-ink bg-surface lg:border-2 lg:shadow-[5px_5px_0_#27272a]"
    :aria-labelledby="titleId"
  >
    <header
      class="flex min-h-[60px] items-center gap-2.5 border-b-2 border-ink bg-highlight py-2 pr-2 pl-4"
    >
      <button
        v-if="narrow"
        type="button"
        class="editorial-button-outline size-11 shrink-0 p-0"
        aria-label="Retour à la liste"
        @click="emit('back')"
      >
        <ArrowLeft :size="18" aria-hidden="true" />
      </button>
      <div class="min-w-0 flex-1">
        <h2
          :id="titleId"
          class="editorial-heading truncate"
          :title="item.values.title"
        >
          {{ item.values.title }}
        </h2>
        <p class="mt-0.5 truncate font-mono text-[11px] font-bold">
          {{ details }}
        </p>
      </div>
      <NuxtLink
        v-if="publicPath && !narrow"
        :to="publicPath"
        target="_blank"
        class="editorial-button-outline min-h-10 shrink-0 px-2.5 py-1"
      >
        Page publique
        <ExternalLink :size="14" aria-hidden="true" />
      </NuxtLink>
      <div v-if="!narrow" class="flex shrink-0">
        <button
          type="button"
          class="editorial-button-outline size-10 min-h-10 p-0"
          aria-label="Film précédent"
          @click="emit('step', -1)"
        >
          <ChevronUp :size="18" aria-hidden="true" />
        </button>
        <button
          type="button"
          class="editorial-button-outline size-10 min-h-10 border-l-0 p-0"
          aria-label="Film suivant"
          @click="emit('step', 1)"
        >
          <ChevronDown :size="18" aria-hidden="true" />
        </button>
      </div>
    </header>

    <div
      v-if="error || conflict"
      class="flex shrink-0 items-start gap-2 border-b-2 border-primary bg-primary-soft px-4 py-2 text-sm text-primary"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p v-if="error">{{ error }}</p>
      <p v-else-if="conflict?.found">
        Ce film a changé entre-temps<template v-if="conflictFields">
          ({{ conflictFields }})</template
        >. Votre saisie est gardée : vérifiez-la, puis enregistrez.
      </p>
      <p v-else>
        Ce film a été fusionné ou retiré. Votre saisie est gardée, mais ne peut
        plus être enregistrée ici.
      </p>
    </div>

    <div
      ref="body"
      class="@container min-h-0 flex-1 overflow-y-auto px-4 py-3.5"
    >
      <AdminMoviePosters ref="posterPicker" :item="item" :drafts="drafts" />
      <div
        :key="item.id"
        class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2.5 lg:grid-cols-12"
      >
        <AdminMovieField
          v-for="{ field, span } in fields"
          :key="field"
          :class="span"
          :item="item"
          :field="field"
          :drafts="drafts"
        />
      </div>
    </div>

    <footer
      class="flex items-center gap-2.5 border-t-2 border-ink px-4 py-2 max-lg:py-2.5"
    >
      <button
        type="button"
        class="editorial-button-outline max-lg:flex-1"
        :disabled="!dirty || saving"
        @click="drafts.cancel(item.id)"
      >
        Annuler
      </button>
      <button
        type="button"
        class="max-lg:flex-1 lg:ml-auto"
        :class="narrow ? 'editorial-button' : 'editorial-button-outline'"
        :disabled="!dirty || saving"
        @click="emit('save')"
      >
        {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
      </button>
      <button
        v-if="!narrow"
        type="button"
        class="editorial-button whitespace-nowrap"
        :disabled="!dirty || saving"
        aria-keyshortcuts="Control+Enter"
        @click="emit('saveNext')"
      >
        Enregistrer et suivant
        <kbd
          class="border border-current px-1 text-[10px] opacity-80 max-xl:hidden"
          aria-hidden="true"
          >Ctrl ↵</kbd
        >
      </button>
    </footer>
  </section>
</template>
