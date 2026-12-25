<script setup lang="ts">
import type { AdminMovieField, AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import {
  adminMovieFieldLabels,
  adminMovieFieldValue,
  adminMovieNonFilmHint,
  adminMovieSelectionSummary,
} from '~/utils/adminMovies'
import { nonFilmTokenOptions } from '~/utils/nonFilm'

const props = defineProps<{
  items: AdminMovieItem[]
  drafts: AdminMovieDrafts
}>()
const emit = defineEmits<{ deselect: [] }>()

const MIXED = 'mixed'
const numberFormatter = new Intl.NumberFormat('fr-FR')
const titleId = useId()
const typeId = useId()
const restoreId = useId()
const summary = computed(() =>
  adminMovieSelectionSummary(props.items, (id) => props.drafts.drafts.get(id)),
)
const saving = computed(() =>
  props.items.some(({ id }) => props.drafts.pending.has(id)),
)
const typeValue = computed(() =>
  summary.value.nonFilm === undefined ? MIXED : (summary.value.nonFilm ?? ''),
)
const hint = computed(() =>
  adminMovieNonFilmHint(summary.value.nonFilm ?? null),
)

function posterUrl(item: AdminMovieItem): string | null {
  const value = adminMovieFieldValue(
    item,
    props.drafts.drafts.get(item.id),
    'poster_url',
  )
  return value === null || Array.isArray(value) ? null : String(value)
}

function selectType(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const { value } = event.target
  if (value === MIXED) return
  for (const { id } of props.items)
    props.drafts.stage(id, 'non_film', value === '' ? null : value)
}

function restoreField(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const { value } = event.target
  const field: AdminMovieField | undefined = summary.value.restorable.find(
    (candidate) => candidate === value,
  )
  event.target.value = ''
  if (field) for (const { id } of props.items) props.drafts.restore(id, field)
}
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
    :aria-labelledby="titleId"
  >
    <header
      class="flex min-h-[60px] items-center gap-2.5 border-b-2 border-ink bg-highlight py-2 pr-2 pl-4"
    >
      <div class="min-w-0 flex-1">
        <h2 :id="titleId" class="editorial-heading" aria-live="polite">
          {{ numberFormatter.format(items.length) }}
          film{{ items.length > 1 ? 's' : '' }}
          sélectionné{{ items.length > 1 ? 's' : '' }}
        </h2>
        <p class="mt-0.5 font-mono text-[11px] font-bold">
          {{ numberFormatter.format(summary.showtimes) }}
          séance{{ summary.showtimes > 1 ? 's' : '' }}
        </p>
      </div>
      <button
        type="button"
        class="editorial-button-outline min-h-10 px-2.5 py-1"
        @click="emit('deselect')"
      >
        Désélectionner
      </button>
    </header>
    <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3.5">
      <div class="grid grid-cols-12 gap-x-3">
        <div class="col-span-7 min-w-0">
          <div class="mb-1 flex min-h-4 items-center gap-1.5">
            <label :for="typeId" class="text-xs font-bold"
              >Type de séance</label
            >
            <AdminMovieMark v-if="summary.nonFilmModified" mark="modified" />
          </div>
          <select
            :id="typeId"
            class="editorial-field"
            :value="typeValue"
            :disabled="saving"
            @change="selectType"
          >
            <option v-if="typeValue === MIXED" :value="MIXED" disabled>
              Plusieurs types
            </option>
            <option value="">Film</option>
            <option
              v-for="option in nonFilmTokenOptions"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
          <p v-if="hint" class="mt-1 text-xs">{{ hint }}</p>
        </div>
        <div class="col-span-5 min-w-0">
          <label :for="restoreId" class="mb-1 block text-xs font-bold leading-4"
            >Restaurer</label
          >
          <select
            :id="restoreId"
            class="editorial-field"
            :disabled="saving || !summary.restorable.length"
            @change="restoreField"
          >
            <option value="">Aucun champ</option>
            <option
              v-for="field in summary.restorable"
              :key="field"
              :value="field"
            >
              {{ adminMovieFieldLabels[field] }}
            </option>
          </select>
        </div>
      </div>
      <ul class="mt-3.5 border-t-2 border-ink">
        <li
          v-for="item in items"
          :key="item.id"
          class="flex items-center gap-2.5 border-b border-ink/20 py-1.5 text-[13px]"
        >
          <PosterImage
            :src="posterUrl(item)"
            alt=""
            sizes="32px"
            class="h-[37px] w-[25px] shrink-0 border border-ink bg-[#e8e6de]"
            image-class="size-full object-cover"
            fallback-class="text-muted"
            fallback-variant="icon-only"
            :fallback-icon-size="14"
          />
          <span class="min-w-0 flex-1 truncate font-bold">{{
            item.values.title
          }}</span>
          <span
            class="max-w-[60%] text-right font-mono text-[11px] font-bold"
            >{{
              summary.changes.get(item.id)
            }}</span
          >
        </li>
      </ul>
    </div>
  </section>
</template>
