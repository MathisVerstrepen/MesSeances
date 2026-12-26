<script setup lang="ts">
import { ExternalLink } from '@lucide/vue'
import type { AdminRatingRun, AdminRatingSite } from '~/types/api'
import {
  adminRatingDuration,
  adminRatingOutcomes,
  adminRatingProblemCount,
  adminRatingProblems,
  adminRatingRead,
  adminRatingState,
  adminRatingUnread,
} from '~/utils/adminRatings'
import {
  formatNextRun,
  formatPastRun,
  formatRunDate,
} from '~/utils/adminSyncScheduleTime'
import { formatCount } from '~/utils/adminTmdbReview'

// One site: what is wrong, its films, its runs and the pages it misread.
const props = defineProps<{
  site: AdminRatingSite
  /** Screened films. */
  films: number
  now: number
}>()

const state = computed(() => adminRatingState(props.site, props.now))
const last = computed(() => props.site.runs[0])
const next = computed(() =>
  props.site.enabled && !props.site.running && props.site.next_run_at
    ? formatNextRun(Date.parse(props.site.next_run_at), props.now)
    : '',
)
const statuses = computed(() => {
  const { films } = props.site
  return [
    { label: 'Notés', value: films.rated },
    { label: 'Sans note sur le site', value: films.unrated },
    { label: 'Page d’un autre film', value: films.mismatch },
    { label: 'Page introuvable', value: films.not_found },
    { label: 'Page illisible', value: films.failed },
    {
      label: 'Jamais lus',
      value: adminRatingUnread(props.site, props.films),
      title:
        'Aucune page connue sur ce site, ou en attente de la première lecture',
    },
  ]
})
const problems = computed(() => adminRatingProblemCount(props.site))

function runState(run: AdminRatingRun, index: number) {
  if (run.outcome === 'succeeded') return 'succeeded'
  if (run.outcome) return 'failed'
  return index === 0 && props.site.running ? 'running' : 'attention'
}
function runLabel(run: AdminRatingRun, index: number): string {
  if (run.outcome) return adminRatingOutcomes[run.outcome]
  return index === 0 && props.site.running ? 'En cours' : 'Interrompue'
}
const heading = 'font-mono text-[11px] leading-[15px] font-bold'
</script>

<template>
  <div class="divide-y divide-line-hover text-[13px]">
    <div
      v-if="state.tone === 'failed'"
      class="border-l-6 border-l-primary bg-primary-soft px-3.5 py-3"
    >
      <p class="text-[13.5px] font-bold text-primary">{{ state.cause }}</p>
      <p class="mt-0.5">Les notes déjà lues restent affichées.</p>
    </div>
    <div
      v-else-if="site.running && last"
      class="px-3.5 py-3"
      role="group"
      aria-label="Lecture en cours"
    >
      <p class="flex justify-between gap-3 font-bold">
        Lecture en cours
        <span class="font-mono text-xs tabular-nums"
          >{{ formatCount(adminRatingRead(last)) }}
          /
          {{ formatCount(last.total) }}</span
        >
      </p>
      <div class="mt-2 h-2.5 border-[1.5px] border-ink" aria-hidden="true">
        <div
          class="h-full bg-ink"
          :style="{ width: `${last.total ? (adminRatingRead(last) / last.total) * 100 : 0}%` }"
        />
      </div>
    </div>
    <p v-else-if="!site.enabled" class="px-3.5 py-3">
      Ce site n’est pas dans
      <code class="font-mono text-xs">RATING_SOURCES</code>, ou les proxys
      manquent.
    </p>

    <dl
      v-if="site.last_success_at || next"
      class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 px-3.5 py-3"
    >
      <template v-if="site.last_success_at">
        <dt>Dernière réussite</dt>
        <dd class="text-right font-mono text-xs leading-5 font-bold">
          {{ formatPastRun(Date.parse(site.last_success_at), now) }}
        </dd>
      </template>
      <template v-if="next">
        <dt>Prochaine lecture</dt>
        <dd class="text-right font-mono text-xs leading-5 font-bold">
          {{ next }}
        </dd>
      </template>
    </dl>

    <section class="px-3.5 py-3" aria-labelledby="rating-films">
      <h3
        id="rating-films"
        class="mb-1.5 flex justify-between"
        :class="heading"
      >
        <span>Films à l’affiche</span>
        <span>{{ formatCount(films) }}</span>
      </h3>
      <dl>
        <div
          v-for="item in statuses"
          :key="item.label"
          class="flex justify-between gap-3 border-t border-line py-[3px]"
          :title="item.title"
        >
          <dt>{{ item.label }}</dt>
          <dd
            class="font-mono text-xs leading-[18px] tabular-nums"
            :class="item.value ? 'font-bold' : 'text-muted'"
          >
            {{ formatCount(item.value) }}
          </dd>
        </div>
      </dl>
    </section>

    <section class="py-3" aria-labelledby="rating-runs">
      <h3 id="rating-runs" class="mb-1.5 px-3.5" :class="heading">
        Dernières lectures
      </h3>
      <p v-if="!site.runs.length" class="px-3.5 text-muted">
        Aucune lecture enregistrée.
      </p>
      <ul v-else>
        <li
          v-for="(run, index) in site.runs"
          :key="run.started_at"
          class="grid min-h-[25px] grid-cols-[14px_82px_minmax(0,1fr)_auto_72px] items-center gap-[7px] px-3.5 font-mono text-xs"
        >
          <AdminSyncOverviewIcon :state="runState(run, index)" label="" />
          <span class="whitespace-nowrap">{{
            formatRunDate(Date.parse(run.started_at))
          }}</span>
          <span
            class="font-sans"
            :class="{ 'text-primary': runState(run, index) === 'failed' }"
            >{{
              runLabel(run, index)
            }}</span
          >
          <span
            class="text-right whitespace-nowrap tabular-nums"
            title="Films lus"
            >{{ formatCount(adminRatingRead(run))
            }}<span class="sr-only"> films lus</span></span
          >
          <span class="text-right whitespace-nowrap">{{
            adminRatingDuration(run) || '—'
          }}</span>
        </li>
      </ul>
    </section>

    <section
      v-if="site.problems.length"
      class="py-3"
      aria-labelledby="rating-problems"
    >
      <h3
        id="rating-problems"
        class="mb-1.5 flex justify-between px-3.5"
        :class="heading"
      >
        <span>Films à vérifier</span>
        <span>{{
          problems > site.problems.length
            ? `${site.problems.length} sur ${formatCount(problems)}`
            : formatCount(problems)
        }}</span>
      </h3>
      <ul>
        <li
          v-for="film in site.problems"
          :key="film.tmdb_id"
          class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-2.5 border-t border-line px-3.5 xl:min-h-9"
        >
          <span class="min-w-0 py-1">
            <span class="block font-semibold [overflow-wrap:anywhere]">{{
              film.title
            }}</span>
            <span class="block text-xs text-zinc-600">{{
              adminRatingProblems[film.status]
            }}</span>
          </span>
          <NuxtLink
            :to="{ path: '/admin/tmdb-matches', query: { tab: 'matched', q: String(film.tmdb_id) } }"
            class="inline-flex min-h-11 items-center text-xs font-semibold underline underline-offset-2 hover:text-primary xl:min-h-8"
            :aria-label="`Identité de ${film.title}`"
            >Identité</NuxtLink
          >
          <a
            :href="film.url"
            target="_blank"
            rel="noopener noreferrer"
            class="grid size-11 place-items-center hover:text-primary xl:size-8"
            :aria-label="`Page de ${film.title}, nouvel onglet`"
          >
            <ExternalLink :size="15" aria-hidden="true" />
          </a>
        </li>
      </ul>
    </section>
  </div>
</template>
