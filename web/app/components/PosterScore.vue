<script setup lang="ts">
import { formatAverage } from '~/utils/movieRatings'

// The average of a film, in the bottom right corner of its poster.
const props = defineProps<{
  slug: string
  /** For posters narrower than a card. */
  small?: boolean
}>()

const scores = useMovieScores()
const average = computed(
  () => scores.known.value.get(props.slug)?.average ?? null,
)
onMounted(() => {
  watch(
    () => props.slug,
    (slug) => scores.request([slug]),
    { immediate: true },
  )
})
</script>

<template>
  <span
    v-if="average !== null"
    class="pointer-events-none absolute right-0 bottom-0 z-10 bg-ink leading-none font-black tracking-[-0.05em] text-white tabular-nums [font-family:'Noto_Sans_Variable',sans-serif]"
    :class="small ? 'pt-[3px] pr-[4px] pb-[3px] pl-[3px] text-[13px]' : 'pt-[6px] pr-[8px] pb-[7px] pl-[7px] text-[18px]'"
    data-poster-score
    role="img"
    :aria-label="`Note ${formatAverage(average)} sur 10`"
  >
    <span aria-hidden="true">{{ formatAverage(average) }}</span>
  </span>
</template>
