<script setup lang="ts">
import { ChevronDown, ExternalLink } from '@lucide/vue'
import allocineLogo from '~/assets/imgs/allocine_logo.svg?no-inline'
import imdbLogo from '~/assets/imgs/IMDb_logo.svg?no-inline'
import letterboxdLogo from '~/assets/imgs/letterboxd_logo.svg?no-inline'
import senscritiqueLogo from '~/assets/imgs/senscritique.svg?no-inline'
import ugcLogo from '~/assets/imgs/ugc_logo.svg?no-inline'
import type { MovieRating, RatingKey } from '~/types/ratings'
import type { RatingLine, RatingSummary } from '~/utils/movieRatings'
import {
  formatAverage,
  formatRatingCount,
  formatScore,
  ratingKeys,
  ratingLabels,
} from '~/utils/movieRatings'

const props = defineProps<{ summary: RatingSummary; titleId: string }>()

const logos = {
  allocine_press: allocineLogo,
  allocine_audience: allocineLogo,
  ugc: ugcLogo,
  senscritique: senscritiqueLogo,
  imdb: imdbLogo,
  letterboxd: letterboxdLogo,
} satisfies Record<RatingKey, string>

const account = useAccountSession()
const signedIn = computed(() => account.session.value?.state === 'complete')
const accountsOpen = computed(() => !!account.session.value?.enabled)

/** The film's only rating, shown without a list. */
const single = computed(() =>
  props.summary.lines.length === 1 ? props.summary.lines[0]! : null,
)
const heading = computed(() => {
  const { average, counted } = props.summary
  if (average === null) return 'Vous ignorez toutes les notes de ce film'
  return counted.length === 1
    ? `Note ${counted[0]!.label}`
    : `Moyenne de ${counted.length} notes`
})
const subheading = computed(() => {
  const { average, counted, defaultAverage } = props.summary
  if (average === null)
    return `${formatAverage(defaultAverage)} avec les poids par défaut`
  if (single.value) return formatRatingCount(single.value.rating)
  if (counted.length === 1) return 'Seule note qui compte pour ce film'
  const scores = counted.map((line) => line.outOf10)
  return `De ${formatAverage(Math.min(...scores))} à ${formatAverage(Math.max(...scores))}`
})
const missing = computed(() => {
  const present = new Set(props.summary.lines.map((line) => line.rating.key))
  const labels = ratingKeys
    .filter((key) => !present.has(key))
    .map((key) => ratingLabels[key])
  return new Intl.ListFormat('fr').format(labels)
})
/** The oldest reading: every rating shown is at least this recent. */
const readOn = computed(() => {
  const oldest = Math.min(
    ...props.summary.lines.map((line) => Date.parse(line.rating.observed_at)),
  )
  return new Intl.DateTimeFormat('fr-FR', {
    dateStyle: 'long',
    timeZone: 'Europe/Paris',
  }).format(oldest)
})

const weightNotes = {
  ignored: 'Ignorée',
  half: 'Compte moitié',
  normal: '',
  double: 'Compte double',
}
/** Why a rating counts differently, nothing when it counts once. */
function lineNote(line: RatingLine) {
  if (line.scarce) return 'Trop peu pour compter'
  // With nothing counted, the heading says it once.
  return props.summary.custom && props.summary.average !== null
    ? weightNotes[line.weight]
    : ''
}
function lineDescription(line: RatingLine) {
  const { score, scale } = line.rating
  const converted =
    scale === 10 ? '' : `, soit ${formatAverage(line.outOf10)} sur 10`
  const note = lineNote(line)
  return `${line.label} : ${formatScore(score)} sur ${scale}${converted}, ${formatRatingCount(line.rating)}.${note ? ` ${note}.` : ''}`
}

// The same axis for every film, from 2 to 10: lower scores are very rare.
function position(outOf10: number) {
  return `${Math.max(0, Math.min(100, ((outOf10 - 2) / 8) * 100))}%`
}

function hasDetail(rating: MovieRating) {
  return !!rating.reviews?.length || !!rating.votes?.length
}
const opened = ref<RatingKey | null>(null)
const list = ref<HTMLElement | null>(null)
async function toggle(key: RatingKey) {
  opened.value = opened.value === key ? null : key
  await nextTick()
  if (opened.value)
    list.value
      ?.querySelector(`[data-rating="${key}"]`)
      ?.scrollIntoView({ block: 'nearest' })
}
</script>

<template>
  <header
    class="flex shrink-0 items-center gap-3.5 pt-3.5 pr-14 pb-3 pl-4 sm:gap-4 sm:pt-4 sm:pb-3.5 sm:pl-5"
  >
    <span
      aria-hidden="true"
      class="pr-[0.06em] pb-1.5 text-[44px] leading-[0.9] font-black tracking-[-0.065em] shadow-[inset_0_-4px_0_#ffcf3f]"
      >{{
        formatAverage(summary.average)
      }}</span
    >
    <div>
      <h2
        :id="titleId"
        class="text-base leading-tight font-extrabold tracking-[-0.01em]"
      >
        <span v-if="summary.average !== null" class="sr-only"
          >{{ formatAverage(summary.average) }}
          sur 10.
        </span>
        {{ heading }}
      </h2>
      <p class="mt-0.5 text-[#5f5f68]">
        {{ subheading }}
        <template v-if="single"><br>Seule note relevée pour ce film</template>
      </p>
    </div>
  </header>

  <div
    class="relative min-h-0 overflow-y-auto overscroll-contain px-4 pb-2.5 sm:px-5"
  >
    <MovieRatingBreakdown
      v-if="single && hasDetail(single.rating)"
      :rating="single.rating"
      class="border-t border-ink pt-2"
    />
    <ul v-else-if="!single" ref="list" class="relative border-t border-ink">
      <li
        v-for="line in summary.lines"
        :key="line.rating.key"
        :data-rating="line.rating.key"
        class="not-first:border-t not-first:border-[#dcdce0]"
      >
        <div
          class="-mr-3.5 grid grid-cols-[minmax(0,1fr)_2.75rem] items-center"
        >
          <component
            :is="hasDetail(line.rating) ? 'button' : 'div'"
            v-bind="hasDetail(line.rating) ? { type: 'button', 'aria-expanded': opened === line.rating.key, 'aria-controls': `${titleId}-${line.rating.key}` } : {}"
            class="group grid min-h-[50px] w-full grid-cols-[1.5rem_minmax(0,1fr)_60px_2rem] items-center gap-x-2 py-[5px] text-left max-[350px]:grid-cols-[1.25rem_minmax(0,1fr)_32px_1.875rem] sm:grid-cols-[1.75rem_minmax(0,1fr)_96px_2.125rem] sm:gap-x-2.5"
            :class="{ 'cursor-pointer': hasDetail(line.rating) }"
            @click="hasDetail(line.rating) && toggle(line.rating.key)"
          >
            <img
              :src="logos[line.rating.key]"
              alt=""
              class="mx-auto max-h-6 max-w-full object-contain sm:max-h-[26px]"
            >
            <span class="min-w-0">
              <span class="sr-only">{{ lineDescription(line) }}</span>
              <span aria-hidden="true">
                <strong
                  class="block leading-[1.3] font-bold"
                  :class="{ 'underline-offset-3 group-hover:underline': hasDetail(line.rating) }"
                  >{{
                    line.label
                  }}</strong
                >
                <span
                  class="flex items-center gap-1 text-xs whitespace-nowrap text-[#5f5f68]"
                >
                  {{ formatScore(line.rating.score) }}/{{ line.rating.scale }}
                  ·
                  <template v-if="hasDetail(line.rating)">
                    <u class="text-ink underline-offset-3">{{
                      formatRatingCount(line.rating)
                    }}</u>
                    <ChevronDown
                      :size="12"
                      class="shrink-0 transition-transform"
                      :class="{ 'rotate-180': opened === line.rating.key }"
                    />
                  </template>
                  <template v-else>{{
                    formatRatingCount(line.rating)
                  }}</template>
                </span>
                <span
                  v-if="lineNote(line)"
                  class="block text-xs leading-[1.35]"
                  :class="line.scarce ? 'text-[#5f5f68]' : 'font-bold'"
                  ><span
                    :class="{ 'shadow-[inset_0_-5px_0_var(--color-highlight)]': !line.scarce }"
                    >{{
                      lineNote(line)
                    }}</span
                  ></span
                >
              </span>
            </span>
            <span
              aria-hidden="true"
              class="relative -my-[5px] h-full min-h-[50px] self-stretch before:absolute before:inset-x-0 before:top-1/2 before:border-t before:border-[#dcdce0]"
            >
              <span
                v-if="summary.average !== null"
                class="absolute inset-y-0 -ml-[1.5px] w-[3px] bg-[#ffcf3f]"
                :style="{ left: position(summary.average) }"
              />
              <span
                class="absolute top-1/2 -mt-[4.5px] -ml-[4.5px] size-[9px] rounded-full"
                :class="line.counted ? 'bg-ink' : 'border-2 border-[#8a8a93] bg-surface'"
                :style="{ left: position(line.outOf10) }"
              />
            </span>
            <span
              aria-hidden="true"
              class="text-right text-lg tracking-[-0.02em] tabular-nums"
              :class="line.counted ? 'font-extrabold' : 'text-[#5f5f68]'"
              >{{
                formatAverage(line.outOf10)
              }}</span
            >
          </component>
          <a
            :href="line.rating.url"
            target="_blank"
            rel="noopener noreferrer"
            class="grid size-11 place-items-center text-[#5f5f68] hover:text-primary"
            :aria-label="`${line.label}, nouvel onglet`"
          >
            <ExternalLink :size="15" aria-hidden="true" />
          </a>
        </div>
        <MovieRatingBreakdown
          v-if="opened === line.rating.key"
          :id="`${titleId}-${line.rating.key}`"
          :rating="line.rating"
          class="pt-2 pb-3.5"
        />
      </li>
    </ul>
    <p v-if="missing && !single" class="pt-3 text-[13px] text-[#5f5f68]">
      Pas de note relevée : {{ missing }}.
    </p>
  </div>

  <footer
    class="mx-4 flex shrink-0 flex-wrap items-center justify-between gap-x-4 border-t border-[#dcdce0] pt-2 pb-[calc(0.5rem+env(safe-area-inset-bottom))] text-[13px] sm:mx-5 sm:pb-2"
  >
    <p>
      <span v-if="summary.custom" class="block">
        <span class="font-bold shadow-[inset_0_-5px_0_var(--color-highlight)]"
          >Vos poids</span
        >
        <template v-if="summary.average !== null">
          ({{ formatAverage(summary.defaultAverage) }}
          par défaut)</template
        >
      </span>
      <span v-else-if="!single" class="block">Chaque note compte autant</span>
      <span class="block text-xs text-[#5f5f68]"
        >{{ single ? 'Note lue' : 'Notes lues' }}
        le {{ readOn }}</span
      >
    </p>
    <a
      v-if="single"
      :href="single.rating.url"
      target="_blank"
      rel="noopener noreferrer"
      class="rating-action"
      >Voir sur {{ single.label.split(' ')[0] }}</a
    >
    <NuxtLink
      v-else-if="signedIn"
      to="/compte/parametres?section=note"
      class="rating-action"
      >Modifier mes poids</NuxtLink
    >
    <NuxtLink v-else-if="accountsOpen" to="/inscription" class="rating-action"
      >Créer un compte pour choisir vos poids</NuxtLink
    >
  </footer>
</template>

<style scoped>
@reference "../assets/css/main.css";

.rating-action {
  @apply inline-flex min-h-11 items-center font-bold underline decoration-1 underline-offset-4 hover:text-primary;
}
</style>
