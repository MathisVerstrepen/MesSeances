<script setup lang="ts">
import type { MovieRating } from '~/types/ratings'
import { voteScores } from '~/utils/movieRatings'

// What makes up one rating: the press titles under their score, or the share
// of the votes each score got.
const props = defineProps<{ rating: MovieRating }>()

const pressGroups = computed(() => {
  const groups = new Map<number, string[]>()
  for (const { outlet, score } of props.rating.reviews ?? []) {
    // A name never breaks across two lines.
    const name = outlet.replaceAll(' ', '\u00a0').replaceAll('-', '\u2011')
    groups.set(score, [...(groups.get(score) ?? []), name])
  }
  return [...groups]
    .sort(([a], [b]) => b - a)
    .map(([score, outlets]) => ({
      score: String(score).replace('.', ','),
      outlets: outlets.join(', '),
    }))
})

const BAR_HEIGHT = 44
const total = computed(() =>
  (props.rating.votes ?? []).reduce((sum, count) => sum + count, 0),
)
// AlloCiné only tells the stars of its written reviews.
const writtenOnly = computed(() => props.rating.key === 'allocine_audience')
const bars = computed(() => {
  const votes = props.rating.votes ?? []
  const scores = voteScores(votes, props.rating.scale)
  const highest = Math.max(...votes)
  return votes.map((count, index) => {
    const share = (count / total.value) * 100
    return {
      score: String(scores[index]).replace('.', ','),
      share: count && share < 0.5 ? '<1' : String(Math.round(share)),
      height: `${Math.max(1, (count / highest) * BAR_HEIGHT)}px`,
    }
  })
})
</script>

<template>
  <div>
    <dl v-if="pressGroups.length">
      <div
        v-for="group in pressGroups"
        :key="group.score"
        class="grid grid-cols-[2.375rem_minmax(0,1fr)] py-1 text-[13px] leading-[19px]"
      >
        <dt class="font-extrabold">
          {{ group.score
          }}<span class="text-[11px] font-normal text-[#5f5f68]"
            >/{{ rating.scale }}</span
          >
        </dt>
        <dd>{{ group.outlets }}</dd>
      </div>
    </dl>
    <template v-else-if="bars.length">
      <p class="text-xs text-[#5f5f68]">
        <template v-if="writtenOnly"
          >Seulement les {{ total.toLocaleString('fr-FR') }}
          critiques écrites, sur {{ rating.count.toLocaleString('fr-FR') }}
          votes, en %. Les demi-étoiles comptent avec l’étoile du
          dessous.</template
        >
        <template v-else
          >Part des votes pour chaque note sur
          {{ rating.scale }}, en %</template
        >
      </p>
      <ol class="mt-2 mb-1.5 flex max-w-[360px] items-end">
        <li
          v-for="bar in bars"
          :key="bar.score"
          class="min-w-0 flex-1 text-center text-xs leading-4 tabular-nums"
        >
          <span class="mr-[3px] block"
            >{{ bar.share
            }}<span class="sr-only">
              % des {{ writtenOnly ? 'critiques' : 'votes' }} :
              {{ bar.score }}
              sur {{ rating.scale }}</span
            ></span
          >
          <span
            aria-hidden="true"
            class="mt-0.5 mr-[3px] block bg-[#8a8a93]"
            :style="{ height: bar.height }"
          />
          <b
            aria-hidden="true"
            class="mr-[3px] block border-t border-ink leading-[18px] font-bold"
            >{{
              bar.score
            }}</b
          >
        </li>
      </ol>
    </template>
  </div>
</template>
