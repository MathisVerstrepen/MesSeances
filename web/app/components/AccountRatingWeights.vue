<script setup lang="ts">
import type {
  RatingExample,
  RatingKey,
  RatingWeight,
  RatingWeights,
} from '~/types/ratings'
import {
  defaultRatingWeights,
  formatAverage,
  ratingKeys,
  ratingLabels,
  ratingShares,
  summarizeRatings,
} from '~/utils/movieRatings'
import { ratingLogos } from '~/utils/ratingLogos'

// How much each rating counts in the average shown on film pages, with the
// effect on a few films on screen.
const stored = useRatingWeights()
const api = useMesSeancesApi()

const steps: { value: RatingWeight; label: string }[] = [
  { value: 'ignored', label: 'Ignorer' },
  { value: 'half', label: 'Moins' },
  { value: 'normal', label: 'Normal' },
  { value: 'double', label: 'Plus' },
]

// Choices not stored yet. The selectors stay usable meanwhile: moving through
// them with the arrow keys makes several choices in a row.
const draft = ref<RatingWeights | null>(null)
const choices = computed(() => draft.value ?? stored.weights.value)
const feedback = ref('')
const saved = ref(false)
const saving = ref(false)
const announcement = ref('')
watch(stored.owner, () => {
  draft.value = null
  feedback.value = ''
  saved.value = false
  announcement.value = ''
})

function same(a: Readonly<RatingWeights>, b: Readonly<RatingWeights>) {
  return ratingKeys.every((key) => a[key] === b[key])
}
const custom = computed(() => !same(choices.value, defaultRatingWeights))
const shares = computed(() => ratingShares(choices.value))
/** The only rating kept, which cannot be ignored too. */
const lastKept = computed(() => {
  const kept = ratingKeys.filter((key) => choices.value[key] !== 'ignored')
  return kept.length === 1 ? kept[0] : undefined
})

function shareLabel(key: RatingKey) {
  return `${Math.round(shares.value[key])}\u00a0%`
}

function choose(key: RatingKey, weight: RatingWeight) {
  draft.value = { ...choices.value, [key]: weight }
  announcement.value = `${ratingLabels[key]} : ${weight === 'ignored' ? 'ignorée' : `${shareLabel(key)} de la moyenne`}.`
  void save()
}

const mode = ref<HTMLElement | null>(null)
function restoreDefaults() {
  draft.value = { ...defaultRatingWeights }
  announcement.value = ''
  // The button disappears with the custom weights.
  mode.value?.focus()
  void save()
}

async function save() {
  feedback.value = ''
  saved.value = false
  // The running save sends this choice next.
  if (saving.value) return
  saving.value = true
  try {
    let sent: RatingWeights | null = null
    while (draft.value && draft.value !== sent && !feedback.value) {
      sent = draft.value
      feedback.value = await stored.save(sent)
    }
    // A save cut short by an account change stores nothing and says nothing.
    saved.value =
      !!sent && stored.ready.value && same(stored.weights.value, sent)
  } finally {
    // Back to what the account stores, whether or not the choice was accepted.
    draft.value = null
    saving.value = false
  }
}

const examples = shallowRef<RatingExample[]>([])
const films = computed(() =>
  examples.value.flatMap(({ slug, title, poster_url, ratings }) => {
    const summary = summarizeRatings(ratings, choices.value)
    if (!summary) return []
    const { average, counted, defaultAverage, lines } = summary
    const before = formatAverage(defaultAverage)
    const now = formatAverage(average)
    const changed = average !== null && now !== before
    let note = 'inchangée'
    if (average === null) note = 'Ses notes sont ignorées'
    else if (counted.length === 1 && lines.length > 1)
      note = `${counted[0]!.label} uniquement`
    else if (changed) note = `au lieu de ${before}`
    else if (!custom.value) note = `${counted.length} notes`
    return [{ slug, title, poster: poster_url, average: now, changed, note }]
  }),
)
/** « L’effet sur trois films », or as many as there are. */
const effectTitle = computed(
  () =>
    ['', 'L’effet sur un film', 'L’effet sur deux films'][films.value.length] ||
    'L’effet sur trois films',
)

const controller = import.meta.client ? new AbortController() : undefined
onMounted(async () => {
  try {
    examples.value = (await api.ratingExamples(controller?.signal)).movies
  } catch {
    // The weights can be set without the examples.
  }
})
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <section aria-labelledby="account-rating">
    <h2 id="account-rating" class="sr-only">Note</h2>
    <div class="min-w-0 space-y-5" :aria-busy="stored.loading.value || saving">
      <div class="space-y-1 text-sm text-muted">
        <p>
          La note d’un film est la moyenne de ces six notes. Choisissez celles
          qui comptent le plus.
        </p>
        <p>
          <strong class="text-ink">Plus</strong>
          compte double,
          <strong class="text-ink">Moins</strong>
          compte moitié,
          <strong class="text-ink">Ignorer</strong>
          retire la note du calcul.
        </p>
      </div>
      <div>
        <div class="flex min-h-11 items-center justify-between gap-4">
          <span
            ref="mode"
            tabindex="-1"
            class="border-2 border-ink px-2 py-0.5 font-mono text-[0.6875rem] leading-[1.4] font-extrabold tracking-[0.08em] whitespace-nowrap uppercase outline-none focus:ring-0"
            :class="[custom ? 'bg-[#ffcf3f]' : 'bg-surface', { invisible: !stored.ready.value }]"
            >{{
              custom ? 'Vos poids' : 'Poids par défaut'
            }}</span
          >
          <button
            v-if="custom"
            type="button"
            class="account-link overview-link"
            :disabled="!stored.editable.value"
            @click="restoreDefaults"
          >
            Rétablir par défaut
          </button>
        </div>
        <fieldset :disabled="!stored.editable.value" class="min-w-0">
          <legend class="sr-only">Poids de chaque note</legend>
          <SegmentedChoice
            v-for="key in ratingKeys"
            :key="key"
            :model-value="choices[key]"
            :pending="!stored.ready.value"
            :name="`rating-${key}`"
            :label="ratingLabels[key]"
            :options="steps.map((step) => ({ ...step, disabled: step.value === 'ignored' && lastKept === key }))"
            class="rating-choice border-t border-ink/20 py-3"
            @update:model-value="choose(key, $event)"
          >
            <template #label>
              <div
                class="grid min-w-0 grid-cols-[1.75rem_minmax(0,1fr)] items-center gap-x-3"
              >
                <img
                  :src="ratingLogos[key]"
                  alt=""
                  class="mx-auto max-h-7 max-w-full object-contain"
                  :class="{ 'opacity-40': choices[key] === 'ignored' }"
                >
                <div class="min-w-0">
                  <div
                    class="flex items-baseline justify-between gap-4 font-semibold"
                    :class="{ 'text-muted': choices[key] === 'ignored' }"
                  >
                    <span aria-hidden="true">{{ ratingLabels[key] }}</span>
                    <span
                      v-if="stored.ready.value"
                      class="font-extrabold whitespace-nowrap tabular-nums"
                      ><template v-if="choices[key] === 'ignored'"
                        >Ignorée</template
                      ><template v-else
                        >{{ shareLabel(key)
                        }}<span class="sr-only"> de la moyenne</span></template
                      ></span
                    >
                  </div>
                  <div aria-hidden="true" class="mt-1.5 h-2 bg-ink/10">
                    <div
                      v-if="stored.ready.value"
                      class="h-full bg-ink transition-[width] duration-200"
                      :style="{ width: `${shares[key]}%` }"
                    />
                  </div>
                  <p v-if="lastKept === key" class="mt-1.5 text-sm text-muted">
                    Gardez au moins une note.
                  </p>
                </div>
              </div>
            </template>
          </SegmentedChoice>
        </fieldset>
        <p class="border-t border-ink/20 pt-3 text-sm text-muted">
          Si un film n’a pas toutes ces notes, celles qui restent se partagent
          la moyenne.
        </p>
      </div>
      <!-- Stays in view below the choices, with the result of each save. -->
      <div
        role="group"
        :aria-labelledby="films.length ? 'account-rating-effect' : undefined"
        class="rating-effect"
        :class="{ 'rating-effect-empty': !films.length }"
      >
        <div class="flex min-h-5 items-center justify-between gap-3">
          <h3
            v-if="films.length"
            id="account-rating-effect"
            class="font-mono text-[0.6875rem] leading-[1.4] font-extrabold tracking-[0.08em] uppercase"
          >
            {{ effectTitle }}
          </h3>
          <p aria-live="polite" class="text-sm text-muted">
            <template v-if="saving">Enregistrement…</template>
            <template v-else-if="saved">Enregistré</template>
            <template v-else-if="stored.loading.value && !stored.ready.value"
              >Chargement…</template
            >
          </p>
        </div>
        <div
          v-if="feedback || stored.error.value"
          role="alert"
          class="account-alert mt-2 px-3! py-2!"
        >
          {{ feedback || stored.error.value }}
          <button
            v-if="!feedback"
            type="button"
            class="account-link ml-2"
            @click="stored.retry"
          >
            Réessayer
          </button>
        </div>
        <ul
          v-if="films.length"
          class="mt-2.5 grid grid-cols-3 divide-x divide-ink/25"
          :class="{ invisible: !stored.ready.value }"
        >
          <li
            v-for="film in films"
            :key="film.slug"
            class="grid min-w-0 grid-cols-[1.5rem_minmax(0,1fr)] content-start items-center gap-x-1.5 px-2 first:pl-0 last:pr-0 min-[375px]:grid-cols-[2rem_minmax(0,1fr)] min-[375px]:gap-x-2 min-[375px]:px-2.5 sm:grid-cols-[3.5rem_minmax(0,1fr)] sm:grid-rows-[auto_auto_1fr] sm:gap-x-3.5 sm:px-4"
          >
            <img
              v-if="film.poster"
              :src="film.poster"
              alt=""
              loading="lazy"
              class="aspect-[2/3] w-full border-2 border-ink bg-[#e8e6de] object-cover sm:row-span-3 sm:self-start"
            >
            <span
              v-else
              class="aspect-[2/3] w-full border-2 border-ink bg-[#e8e6de] sm:row-span-3 sm:self-start"
            />
            <span
              class="justify-self-start border-2 px-1 py-0.5 [font-family:'Noto_Sans_Variable',sans-serif] text-[1.375rem] leading-none font-black tracking-[-0.05em] tabular-nums min-[375px]:text-[1.625rem] sm:py-1 sm:text-[2rem]"
              :class="film.changed ? 'border-ink bg-[#ffcf3f]' : 'border-transparent'"
              >{{
                film.average
              }}</span
            >
            <span
              class="col-span-2 mt-1.5 line-clamp-2 text-xs leading-tight font-semibold [overflow-wrap:anywhere] sm:col-span-1 sm:col-start-2 sm:text-sm"
              >{{
                film.title
              }}</span
            >
            <span
              class="col-span-2 text-xs leading-[1.35] text-[#52525b] sm:col-span-1 sm:col-start-2"
              >{{
                film.note
              }}</span
            >
          </li>
        </ul>
      </div>
      <p aria-live="polite" class="sr-only">{{ announcement }}</p>
    </div>
  </section>
</template>

<style scoped>
@reference "../assets/css/main.css";

/* Keyboard focus never lands under the site header or the panel below. */
.rating-choice :deep(input) {
  @apply scroll-mt-36 scroll-mb-52;
}
.rating-effect {
  @apply sticky bottom-0 z-30 -mx-4 border-y-2 border-ink bg-[#f8f7f2] px-4 pt-2.5 pb-3 sm:bottom-4 sm:mx-0 sm:border-2 sm:pt-3.5 sm:pb-4 sm:shadow-[5px_5px_0_#27272a];
}
.rating-effect-empty {
  @apply static border-0 bg-transparent p-0 shadow-none sm:border-0 sm:p-0 sm:shadow-none;
}
@media (height <= 560px) {
  .rating-effect {
    @apply static;
  }
}
</style>
