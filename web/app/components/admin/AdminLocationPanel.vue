<script setup lang="ts">
import {
  ArrowLeft,
  Check,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  LoaderCircle,
  RefreshCw,
  Search,
  X,
} from '@lucide/vue'
import type { useAdminTheaterPosition } from '~/composables/useAdminTheaterPosition'
import type {
  AdminTheaterLocationCandidate,
  AdminTheaterPosition,
} from '~/types/api'
import { cinemaProviderLabels } from '~/utils/adminCinemaFilters'
import {
  candidateDetail,
  candidateTitle,
  currentPoint,
  formatMove,
  formatPoint,
  formatLocationDate,
  moveDistanceKm,
  theaterAddress,
} from '~/utils/adminTheaterLocations'

const props = defineProps<{
  items: readonly AdminTheaterPosition[]
  open: AdminTheaterPosition | null
  position: ReturnType<typeof useAdminTheaterPosition>
  hasPrevious: boolean
  hasNext: boolean
  /** Alone on a narrow screen. */
  stacked: boolean
}>()
const emit = defineEmits<{
  open: [id: string]
  step: [offset: number]
  close: []
  save: [next: boolean]
  verify: [next: boolean]
}>()

const {
  candidates,
  searching,
  searchError,
  choice,
  point,
  input,
  inputError,
  inputPending,
  results,
  saving,
  saveError,
  retrySearch,
  chooseCandidate,
  choosePoint,
  chooseResult,
  submitInput,
  clearInput,
} = props.position
const field = useTemplateRef<HTMLInputElement>('field')
const title = useTemplateRef<HTMLElement>('title')

const canVerify = computed(
  () =>
    props.open !== null &&
    props.open.updated_at !== null &&
    currentPoint(props.open) !== null &&
    (props.open.check !== undefined || !props.open.published),
)
const isCurrent = computed(() => choice.value.kind === 'current')
const chosenCandidate = computed(() =>
  choice.value.kind === 'candidate'
    ? candidates.value[choice.value.index]
    : undefined,
)
const moved = computed(() =>
  props.open && !isCurrent.value
    ? moveDistanceKm(props.open, point.value)
    : null,
)
/** An address a few metres away is the same place. */
const isMoved = computed(() => (moved.value ?? 0) >= 0.005)
const origin = computed(() => {
  const { open } = props
  if (!open) return ''
  if (open.status !== 'manual') return open.label ?? 'IGN'
  return open.verified_at
    ? `Vérifiée le ${formatLocationDate(open.verified_at)}`
    : 'Position manuelle'
})
const legend = computed(() => {
  const published = props.items.filter((item) => item.published)
  const manual = published.filter((item) => item.status === 'manual').length
  return [
    { label: 'IGN', count: published.length - manual, color: 'bg-ink' },
    { label: 'Manuelle', count: manual, color: 'bg-accent' },
  ]
})
const number = new Intl.NumberFormat('fr-FR')

const options = computed(() =>
  candidates.value.map((candidate, index) => ({
    index,
    candidate,
    chosen: choice.value.kind === 'candidate' && choice.value.index === index,
  })),
)
const option =
  'flex min-h-[54px] min-w-0 items-center gap-2.5 px-3 py-1.5 text-left lg:min-h-[62px] disabled:cursor-default'
const selected =
  'bg-highlight/55 outline-4 -outline-offset-4 outline-accent focus-visible:outline-ink'
const badge =
  'grid size-7 shrink-0 place-items-center border-2 border-ink font-mono text-sm font-bold'

const focusTitle = () => title.value?.focus({ preventScroll: true })

/** The field and its results go away: the shortcuts work again. */
function takeResult(result: AdminTheaterLocationCandidate) {
  chooseResult(result)
  focusTitle()
}

function leaveField() {
  clearInput()
  focusTitle()
}

defineExpose({ focusTitle })
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col bg-surface"
    :aria-label="open?.name ?? 'Carte des cinémas'"
  >
    <template v-if="open">
      <div
        class="flex shrink-0 items-center gap-2.5 border-b-2 border-ink bg-highlight py-1.5 pr-2.5 pl-2.5 lg:min-h-[62px] lg:pl-4"
      >
        <button
          v-if="stacked"
          type="button"
          class="grid size-11 shrink-0 place-items-center"
          aria-label="Retour à la liste"
          @click="emit('close')"
        >
          <ArrowLeft :size="18" aria-hidden="true" />
        </button>
        <div class="min-w-0 flex-1">
          <h2
            ref="title"
            tabindex="-1"
            class="editorial-heading truncate text-xl leading-tight outline-none focus-visible:ring-0"
          >
            {{ open.name }}
          </h2>
          <p class="text-[13px] font-semibold lg:truncate">
            {{ theaterAddress(open) }}
          </p>
        </div>
        <p
          class="hidden shrink-0 font-mono text-[11px] font-bold xl:block"
          :title="`${open.provider} · ${open.provider_theater_id}`"
        >
          {{ cinemaProviderLabels[open.provider] }} ·
          {{ number.format(open.upcoming_showtimes) }}
          séances
        </p>
        <NuxtLink
          v-if="!stacked"
          :to="`/cinema/${encodeURIComponent(open.slug)}`"
          target="_blank"
          class="editorial-button-outline min-h-10 shrink-0 bg-surface px-2.5 py-0"
        >
          <span class="max-xl:sr-only">Page publique</span>
          <ExternalLink :size="14" aria-hidden="true" />
        </NuxtLink>
        <div
          v-if="!stacked"
          class="flex shrink-0 gap-0.5 border-2 border-ink bg-ink"
        >
          <button
            v-for="step in [
              { offset: -1, label: 'Cinéma précédent', enabled: hasPrevious, icon: ChevronUp },
              { offset: 1, label: 'Cinéma suivant', enabled: hasNext, icon: ChevronDown },
            ]"
            :key="step.offset"
            type="button"
            class="grid size-9 place-items-center bg-surface enabled:hover:bg-canvas disabled:text-line-hover"
            :aria-label="step.label"
            :disabled="!step.enabled"
            @click="emit('step', step.offset)"
          >
            <component :is="step.icon" :size="16" aria-hidden="true" />
          </button>
        </div>
        <button
          v-if="!stacked"
          type="button"
          class="grid size-9 shrink-0 place-items-center hover:text-primary"
          aria-label="Fermer"
          @click="emit('close')"
        >
          <X :size="18" aria-hidden="true" />
        </button>
      </div>

      <div
        class="grid shrink-0 divide-line border-b-2 border-ink max-lg:divide-y lg:auto-cols-fr lg:grid-flow-col lg:divide-x-2 lg:divide-ink"
        role="group"
        aria-label="Point proposé"
        :aria-busy="searching"
      >
        <button
          v-for="{ candidate, index, chosen } in options"
          :key="index"
          type="button"
          :class="[option, chosen ? selected : 'hover:bg-highlight/25']"
          :aria-pressed="chosen"
          :disabled="saving"
          @click="chooseCandidate(index)"
        >
          <span
            :class="[badge, chosen ? 'bg-accent text-white' : 'bg-surface']"
            >{{
              index + 1
            }}</span
          >
          <span class="min-w-0">
            <span
              class="line-clamp-2 text-[13px] leading-tight font-semibold"
              :title="candidate.label"
              >{{
                candidateTitle(candidate)
              }}</span
            >
            <span class="mt-0.5 block font-mono text-[11px] font-bold">
              <span class="text-muted">{{ candidateDetail(candidate) }}</span>
              <span v-if="!candidate.same_city" class="text-primary">
                Autre commune</span
              >
            </span>
          </span>
        </button>
        <div
          v-if="searching"
          class="flex min-h-[54px] items-center gap-2.5 px-3 text-[13px] font-semibold lg:min-h-[62px]"
          role="status"
        >
          <LoaderCircle
            :size="16"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          Recherche IGN…
        </div>
        <div
          v-else-if="searchError || !candidates.length"
          class="flex min-h-[54px] flex-wrap items-center gap-x-3 px-3 text-[13px] font-semibold lg:min-h-[62px]"
          :role="searchError ? 'alert' : undefined"
        >
          <span :class="{ 'text-primary': searchError }">{{
            searchError || 'Aucune adresse IGN'
          }}</span>
          <button
            v-if="searchError"
            type="button"
            class="inline-flex min-h-11 items-center gap-1.5 underline underline-offset-2 lg:min-h-8"
            @click="retrySearch"
          >
            <RefreshCw :size="14" aria-hidden="true" />
            Réessayer
          </button>
        </div>
        <button
          type="button"
          :class="[option, choice.kind === 'point' ? selected : 'hover:bg-highlight/25']"
          :aria-pressed="choice.kind === 'point'"
          :disabled="saving"
          @click="field?.focus()"
        >
          <span
            :class="[badge, choice.kind === 'point' ? 'bg-accent text-white' : 'bg-surface']"
            aria-hidden="true"
            >+</span
          >
          <span class="min-w-0">
            <span class="block text-[13px] leading-tight font-semibold"
              >Autre point</span
            >
            <span
              class="mt-0.5 block truncate font-mono text-[11px] font-bold text-muted"
              >{{
                choice.kind === 'point' && choice.label ? choice.label : 'sur la carte'
              }}</span
            >
          </span>
        </button>
      </div>
    </template>

    <div class="relative flex min-h-0 flex-1 max-lg:min-h-80">
      <ClientOnly>
        <LazyAdminLocationMap
          class="flex-1"
          :items="items"
          :open="open"
          :candidates="candidates"
          :choice="choice"
          :point="point"
          @open="emit('open', $event)"
          @pick="choosePoint"
          @candidate="chooseCandidate"
        />
        <template #fallback>
          <div class="flex-1 bg-[#f1ede4]"></div>
        </template>
      </ClientOnly>

      <!-- Kept out of the map: it also works when the map does not. -->
      <form
        v-if="open"
        class="absolute top-3 left-3 z-20 w-[min(400px,calc(100%-84px))]"
        @submit.prevent="submitInput"
        @keydown.esc.prevent.stop="leaveField"
      >
        <label class="relative block">
          <span class="sr-only">Adresse, coordonnées ou lien</span>
          <LoaderCircle
            v-if="inputPending"
            :size="16"
            class="absolute top-1/2 left-3 -mt-2 motion-safe:animate-spin"
            aria-hidden="true"
          />
          <Search
            v-else
            :size="16"
            class="absolute top-1/2 left-3 -translate-y-1/2"
            aria-hidden="true"
          />
          <input
            ref="field"
            v-model="input"
            type="text"
            autocomplete="off"
            spellcheck="false"
            placeholder="Adresse, coordonnées ou lien"
            enterkeyhint="search"
            class="h-11 w-full border-2 border-ink bg-surface pr-3 pl-[38px] text-base sm:text-sm"
            :aria-invalid="inputError ? true : undefined"
            :aria-describedby="inputError ? 'location-input-error' : undefined"
            :disabled="saving"
          >
        </label>
        <p
          v-if="inputError"
          id="location-input-error"
          class="editorial-alert border-t-0 px-3 py-1.5 font-semibold"
          role="alert"
        >
          {{ inputError }}
        </p>
        <ul
          v-if="results?.length"
          class="border-2 border-t-0 border-ink bg-surface shadow-[4px_4px_0_#27272a]"
          aria-label="Adresses trouvées"
        >
          <li
            v-for="result in results"
            :key="`${result.latitude},${result.longitude}`"
            class="not-last:border-b not-last:border-line"
          >
            <button
              type="button"
              class="block min-h-11 w-full px-3 py-1.5 text-left text-[13px] font-semibold hover:bg-highlight/50 focus-visible:bg-highlight/50"
              @click="takeResult(result)"
            >
              {{ result.label }}
              <span class="font-mono text-[11px] text-muted">{{
                candidateDetail(result)
              }}</span>
            </button>
          </li>
        </ul>
      </form>

      <dl
        v-if="!open"
        class="pointer-events-none absolute bottom-3 left-3 grid grid-cols-[auto_1fr_auto] items-center gap-x-2 gap-y-1 border-2 border-ink bg-surface px-3 py-2 font-mono text-xs font-bold"
      >
        <template v-for="entry in legend" :key="entry.label">
          <span
            class="size-2.5 rounded-full"
            :class="entry.color"
            aria-hidden="true"
          ></span>
          <dt class="pr-4">{{ entry.label }}</dt>
          <dd class="text-right">{{ number.format(entry.count) }}</dd>
        </template>
      </dl>
    </div>

    <template v-if="open">
      <p
        v-if="saveError"
        class="editorial-alert shrink-0 border-x-0 border-b-0 px-3.5 py-2 font-semibold"
        role="alert"
      >
        {{ saveError }}
      </p>
      <div
        class="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2.5 border-t-2 border-ink px-3.5 py-2 lg:min-h-[62px]"
      >
        <div
          class="min-w-0 flex-1 basis-full font-mono text-xs font-bold"
          :class="stacked ? 'sm:basis-52' : 'xl:basis-52'"
        >
          <template v-if="point">
            <p>{{ formatPoint(point) }}</p>
            <p v-if="moved !== null && isMoved" class="mt-1 text-muted">
              Déplacé de {{ formatMove(moved) }}
            </p>
            <p
              v-else-if="chosenCandidate"
              class="mt-1"
              :class="chosenCandidate.same_city ? 'text-muted' : 'text-primary'"
            >
              {{ chosenCandidate.city }}
              {{ chosenCandidate.postal_code }}
              <Check
                v-if="chosenCandidate.same_city"
                :size="13"
                class="inline"
                role="img"
                aria-label="Même commune"
              />
              <template v-else>· Autre commune</template>
            </p>
            <p
              v-else-if="isCurrent"
              class="mt-1 truncate text-muted"
              :title="origin"
            >
              {{ origin }}
            </p>
            <p v-else class="mt-1 truncate text-muted">
              {{ (choice.kind === 'point' && choice.label) || 'Point choisi' }}
            </p>
          </template>
          <p v-else class="text-muted">Choisissez un point</p>
        </div>
        <button
          v-if="canVerify && !isCurrent"
          type="button"
          class="editorial-button-outline max-xl:flex-1"
          :aria-disabled="saving"
          @click="emit('verify', true)"
        >
          Position correcte
        </button>
        <button
          v-else-if="!isCurrent && !stacked"
          type="button"
          class="editorial-button-outline disabled:opacity-50 max-xl:flex-1"
          :disabled="!point"
          :aria-disabled="saving"
          @click="emit('save', false)"
        >
          Enregistrer
        </button>
        <button
          type="button"
          class="editorial-button mr-[3px] max-xl:flex-1"
          :disabled="isCurrent ? !canVerify : !point"
          :aria-disabled="saving"
          @click="isCurrent ? emit('verify', true) : emit('save', true)"
        >
          <LoaderCircle
            v-if="saving"
            :size="16"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          {{
            isCurrent && canVerify ? 'Position correcte' : 'Enregistrer et suivant'
          }}
          <AdminTmdbKey label="Ctrl ↵" />
        </button>
      </div>
    </template>
  </section>
</template>
