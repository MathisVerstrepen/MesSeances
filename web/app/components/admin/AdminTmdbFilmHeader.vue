<script setup lang="ts">
import { CalendarDays, ExternalLink } from '@lucide/vue'
import type { AdminPendingMatch } from '~/types/api'
import { adminPendingMatchStatusLabel } from '~/utils/adminTmdbMatches'
import {
  reviewRuntime,
  countLabel,
  formatScreening,
  providerLabel,
  reviewSourceKey,
  screeningLanguage,
  screeningPlace,
} from '~/utils/adminTmdbReview'

const props = defineProps<{ match: AdminPendingMatch }>()
const { queue } = useAdminTmdbReview()

const next = computed(() => props.match.next_showtime)
const language = computed(() => screeningLanguage(next.value?.language))
const job = computed(() =>
  queue.jobByKey.value.get(reviewSourceKey(props.match)),
)
</script>

<template>
  <header
    class="flex items-start gap-3 px-3 py-3 lg:justify-between lg:gap-4 lg:px-4 lg:pt-3 lg:pb-2.5 min-[100rem]:px-5"
  >
    <AdminTmdbPoster
      :src="match.source_poster_url"
      sizes="54px"
      :icon-size="18"
      class="w-[54px] border-2 lg:hidden"
    />
    <div class="min-w-0">
      <h2
        class="editorial-heading [overflow-wrap:anywhere] tracking-[-0.05em] lg:text-2xl lg:leading-[1.05] min-[100rem]:text-[28px]"
        tabindex="-1"
      >
        {{ match.source_title }}
      </h2>
      <p
        class="mt-1.5 flex flex-wrap items-center gap-x-3.5 gap-y-1 text-[13px]"
      >
        <strong class="lg:hidden">{{
          match.source_runtime_minutes ? reviewRuntime(match.source_runtime_minutes) : 'Durée inconnue'
        }}</strong>
        <strong
          >{{ providerLabel(match.source_provider)
          }}<template v-if="next">
            · {{ screeningPlace(next) }}</template
          ></strong
        >
        <span v-if="next" class="inline-flex items-center gap-1">
          <CalendarDays :size="14" aria-hidden="true" />
          <span class="sr-only">Prochaine séance :</span>
          <time :datetime="next.start_time">{{
            formatScreening(next.start_time)
          }}</time>
        </span>
        <span
          v-if="language"
          class="border-2 border-ink bg-highlight px-1.5 font-mono text-[11.5px] font-bold"
          >{{
            language.replace('_', ' ')
          }}</span
        >
        <span>{{
          match.showtime_count
            ? countLabel(match.showtime_count, 'séance')
            : 'Aucune séance à venir'
        }}</span>
        <span class="text-muted [overflow-wrap:anywhere] max-lg:hidden">{{
          match.source_movie_id
        }}</span>
        <a
          v-if="match.source_detail_url"
          :href="match.source_detail_url"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1 font-semibold text-accent lg:hidden"
        >
          Fiche cinéma
          <ExternalLink :size="12" aria-hidden="true" />
          <span class="sr-only">(nouvel onglet)</span>
        </a>
      </p>
    </div>
    <span
      class="shrink-0 border-2 px-1.5 font-mono text-[11.5px] font-bold max-lg:hidden"
      :class="
        match.status === 'review_required' && match.evaluated_at !== null ||
        match.status === 'matched'
          ? 'border-ink bg-highlight'
          : 'border-ink bg-surface'
      "
      >{{
        adminPendingMatchStatusLabel(match)
      }}</span
    >
  </header>
  <AdminTmdbFailure v-if="job?.state === 'failed'" :job="job" />
</template>
