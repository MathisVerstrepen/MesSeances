<script setup lang="ts">
import { Search } from '@lucide/vue'
import type { AdminTheater } from '~/types/api'
import { fileSearch, suggestCinemas } from '~/utils/adminCinemaFiles'
import { cinemaCount } from '~/utils/adminCinemaFilters'

/** Search of the cinema a file belongs to. */
const props = defineProps<{
  file: string
  cinemas: AdminTheater[]
  /** Cinemas that already have a photo to send. */
  taken: ReadonlySet<string>
}>()
const emit = defineEmits<{ associate: [cinema: string] }>()

const search = ref(fileSearch(props.file))
const input = useTemplateRef<HTMLInputElement>('input')
const results = computed(() => suggestCinemas(search.value, props.cinemas))

defineExpose({
  focus() {
    input.value?.focus()
    input.value?.select()
  },
})
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-col">
    <div class="relative mb-3">
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
        aria-hidden="true"
      />
      <input
        ref="input"
        v-model="search"
        type="search"
        class="editorial-field pl-10"
        aria-label="Chercher le cinéma de cette photo"
        placeholder="Cinéma ou ville"
        autocomplete="off"
        maxlength="256"
      >
    </div>
    <ul
      class="min-h-0 flex-1 overflow-y-auto overscroll-contain border-t-2 border-ink"
      aria-label="Cinémas proposés"
    >
      <li
        v-for="cinema in results"
        :key="cinema.theater_id"
        class="flex items-center justify-between gap-3 border-b border-line-hover/60 py-2 pr-1"
      >
        <span class="min-w-0">
          <span class="block truncate text-[13px] leading-tight font-bold">{{
            cinema.name
          }}</span>
          <span class="block truncate text-xs text-muted">
            {{ cinema.city }}
            · {{ cinemaCount(cinema.upcoming_showtimes, 'séance') }}
          </span>
        </span>
        <span
          v-if="taken.has(cinema.theater_id)"
          class="shrink-0 text-xs text-muted"
          >Déjà une photo à envoyer</span
        >
        <button
          v-else
          type="button"
          class="editorial-button-outline min-h-9 shrink-0 px-3 py-1"
          :aria-label="`Associer à ${cinema.name}, ${cinema.city}`"
          @click="emit('associate', cinema.theater_id)"
        >
          Associer
        </button>
      </li>
      <li v-if="!results.length" class="py-4 text-sm text-muted" role="status">
        Aucun cinéma trouvé
      </li>
    </ul>
  </div>
</template>
