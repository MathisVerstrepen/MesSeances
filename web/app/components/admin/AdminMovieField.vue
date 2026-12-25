<script setup lang="ts">
import { ExternalLink, Undo2 } from '@lucide/vue'
import type { AdminMovieField, AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import {
  UNREADABLE_ADMIN_MOVIE_INPUT,
  adminMovieFieldLabels,
  adminMovieFieldMark,
  adminMovieFieldValue,
  adminMovieInputMatches,
  adminMovieInputText,
  adminMovieNonFilmHint,
  formatAdminMovieValue,
  isAdminMovieFieldOverridden,
  parseAdminMovieInput,
} from '~/utils/adminMovies'
import { nonFilmTokenOptions } from '~/utils/nonFilm'
import { safeBackdropUrl } from '~/utils/safeImageUrl'

const props = defineProps<{
  item: AdminMovieItem
  field: AdminMovieField
  drafts: AdminMovieDrafts
}>()

const id = useId()
const draft = computed(() => props.drafts.drafts.get(props.item.id))
const value = computed(() =>
  adminMovieFieldValue(props.item, draft.value, props.field),
)
const mark = computed(() =>
  adminMovieFieldMark(props.item, draft.value, props.field),
)
const overridden = computed(() =>
  isAdminMovieFieldOverridden(props.item, draft.value, props.field),
)
const disabled = computed(() => props.drafts.pending.has(props.item.id))
const error = computed(
  () => props.drafts.validation.get(props.item.id)?.[props.field],
)
/** Saved by someone else while this field was being changed. */
const savedMeanwhile = computed(() => {
  const conflict = props.drafts.conflicts.get(props.item.id)
  return conflict?.changedFields.includes(props.field) &&
    draft.value?.operations[props.field]
    ? formatAdminMovieValue(props.field, props.item.values[props.field]) ||
        'vide'
    : ''
})
const automatic = computed(
  () =>
    formatAdminMovieValue(props.field, props.item.automatic[props.field]) ||
    'vide',
)
const label = computed(() => {
  if (props.field === 'poster_url') return 'URL de l’affiche'
  if (props.field === 'runtime_minutes') return 'Durée (min)'
  return adminMovieFieldLabels[props.field]
})
const hint = computed(() =>
  props.field === 'non_film' ? adminMovieNonFilmHint(value.value) : '',
)
const trailerUrl = computed(() =>
  props.field.startsWith('trailer') &&
  value.value &&
  !error.value &&
  !Array.isArray(value.value)
    ? `https://www.youtube.com/watch?v=${value.value}`
    : '',
)
const backdropUrl = computed(() =>
  props.field === 'backdrop_url' && !Array.isArray(value.value)
    ? safeBackdropUrl(value.value === null ? null : String(value.value))
    : null,
)
const describedBy = computed(
  () =>
    [
      error.value ? `${id}-error` : '',
      savedMeanwhile.value ? `${id}-saved` : '',
      hint.value ? `${id}-hint` : '',
      overridden.value && props.field !== 'poster_url' ? `${id}-auto` : '',
    ]
      .filter(Boolean)
      .join(' ') || undefined,
)

// The text stays as typed, « Drame, » included, until the value itself moves.
const text = ref(
  value.value === UNREADABLE_ADMIN_MOVIE_INPUT
    ? ''
    : adminMovieInputText(props.field, value.value),
)
const input = ref<HTMLInputElement | null>(null)
let unreadable = false
watch(value, (next) => {
  if (next === UNREADABLE_ADMIN_MOVIE_INPUT) return
  // Cancelled or restored: a date typed halfway would otherwise stay visible.
  if (unreadable && input.value) input.value.value = ''
  unreadable = false
  if (!adminMovieInputMatches(props.field, text.value, next))
    text.value = adminMovieInputText(props.field, next)
})

function update(event: Event) {
  const target = event.target
  if (
    !(target instanceof HTMLInputElement) &&
    !(target instanceof HTMLTextAreaElement) &&
    !(target instanceof HTMLSelectElement)
  )
    return
  if (target.validity.badInput) {
    unreadable = true
    // What the browser reports: writing anything else would erase the typing.
    text.value = target.value
    props.drafts.stage(props.item.id, props.field, UNREADABLE_ADMIN_MOVIE_INPUT)
    return
  }
  // Leaving a field that did not change must not make it manual.
  if (event.type === 'blur' && target.value === text.value && !unreadable)
    return
  unreadable = false
  text.value = target.value
  props.drafts.stage(
    props.item.id,
    props.field,
    parseAdminMovieInput(props.field, target.value),
  )
}
</script>

<template>
  <div class="min-w-0">
    <div class="mb-1 flex min-h-4 items-center gap-1.5 whitespace-nowrap">
      <label :for="id" class="text-xs font-bold text-ink">{{ label }}</label>
      <AdminMovieMark
        v-if="mark !== 'auto' && field !== 'poster_url'"
        :mark="mark"
      />
      <span class="ml-auto flex items-center gap-2">
        <button
          v-if="overridden"
          type="button"
          class="inline-flex items-center gap-1 font-mono text-[11px] font-bold leading-4 text-accent underline underline-offset-2 hover:text-accent-hover disabled:opacity-50 max-lg:-my-2 max-lg:min-h-8"
          :disabled="disabled"
          :aria-label="`Restaurer la valeur automatique : ${label}`"
          @click="drafts.restore(item.id, field)"
        >
          <Undo2 :size="12" aria-hidden="true" />
          Restaurer
        </button>
        <a
          v-if="trailerUrl"
          :href="trailerUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="text-accent hover:text-accent-hover"
          :aria-label="`Voir la ${label.toLowerCase().replace(/v[fo]$/, (code) => code.toUpperCase())}`"
        >
          <ExternalLink :size="14" aria-hidden="true" />
        </a>
      </span>
    </div>
    <select
      v-if="field === 'non_film'"
      :id="id"
      :data-movie-field="field"
      class="editorial-field"
      :value="text"
      :disabled="disabled"
      :aria-invalid="error ? 'true' : undefined"
      :aria-describedby="describedBy"
      @change="update"
    >
      <option value="">Film</option>
      <option
        v-for="option in nonFilmTokenOptions"
        :key="option.value"
        :value="option.value"
      >
        {{ option.label }}
      </option>
    </select>
    <textarea
      v-else-if="field === 'overview'"
      :id="id"
      :data-movie-field="field"
      class="editorial-field block h-20 resize-y text-[13px] leading-snug read-only:opacity-60 max-lg:h-32"
      maxlength="10000"
      :value="text"
      :readonly="disabled"
      :aria-invalid="error ? 'true' : undefined"
      :aria-describedby="describedBy"
      @input="update"
    />
    <div v-else class="flex">
      <img
        v-if="backdropUrl"
        :src="backdropUrl"
        alt=""
        width="78"
        height="44"
        loading="lazy"
        referrerpolicy="no-referrer"
        class="h-11 w-[78px] shrink-0 border-2 border-r-0 border-ink object-cover"
      >
      <input
        :id="id"
        ref="input"
        :data-movie-field="field"
        class="editorial-field read-only:opacity-60"
        :type="field === 'release_date' ? 'date' : 'text'"
        :inputmode="field === 'runtime_minutes' ? 'numeric' : undefined"
        :maxlength="field.startsWith('trailer') ? 11 : 4096"
        :placeholder="field === 'genres' ? 'Drame, Histoire' : undefined"
        :value="text"
        :readonly="disabled"
        :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="describedBy"
        autocomplete="off"
        spellcheck="false"
        @input="update"
        @blur="update"
      >
    </div>
    <p v-if="hint" :id="`${id}-hint`" class="mt-1 text-xs text-ink">
      {{ hint }}
    </p>
    <p
      v-if="error"
      :id="`${id}-error`"
      class="mt-1 text-xs font-semibold text-primary"
    >
      {{ error }}
    </p>
    <p
      v-if="savedMeanwhile"
      :id="`${id}-saved`"
      class="mt-1 truncate text-xs font-semibold text-primary"
      :title="savedMeanwhile"
    >
      Enregistré entre-temps : {{ savedMeanwhile }}
    </p>
    <p
      v-if="overridden && field !== 'poster_url'"
      :id="`${id}-auto`"
      class="mt-1 truncate text-xs text-muted"
      :title="automatic"
    >
      Automatique : {{ automatic }}
    </p>
  </div>
</template>
