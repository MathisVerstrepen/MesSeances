<script setup lang="ts">
import type { AdminRatingSite, AdminRatingSource } from '~/types/api'
import {
  adminRatingDuration,
  adminRatingProblemCount,
  adminRatingRead,
  adminRatingSiteNames,
  adminRatingState,
} from '~/utils/adminRatings'
import { formatNextRun, formatPastRun } from '~/utils/adminSyncScheduleTime'
import { formatCount } from '~/utils/adminTmdbReview'
import { ratingLogos } from '~/utils/ratingLogos'

const props = defineProps<{
  sites: readonly AdminRatingSite[]
  /** Screened films, those each site should rate. */
  films: number
  open: AdminRatingSource | null
  now: number
}>()
const emit = defineEmits<{ open: [source: AdminRatingSource] }>()

const rows = computed(() =>
  props.sites.map((site) => {
    const [last] = site.runs
    const at = last ? last.started_at : site.last_success_at
    return {
      site,
      name: adminRatingSiteNames[site.source],
      logo: ratingLogos[
        site.source === 'allocine' ? 'allocine_press' : site.source
      ],
      state: adminRatingState(site, props.now),
      last: at ? formatPastRun(Date.parse(at), props.now) : '—',
      // Nothing was due in a run without films.
      read: last?.total
        ? `${formatCount(adminRatingRead(last))} / ${formatCount(last.total)}`
        : last
          ? '0'
          : '—',
      duration: last ? adminRatingDuration(last) || '—' : '—',
      next:
        site.enabled && !site.running && site.next_run_at
          ? formatNextRun(Date.parse(site.next_run_at), props.now)
          : '—',
      share: props.films ? (site.films.rated / props.films) * 100 : 0,
      splits: site.splits
        ? `${formatCount(site.splits)} / ${formatCount(site.ratings)}`
        : '—',
      problems: adminRatingProblemCount(site),
    }
  }),
)

const heading =
  'h-[30px] px-2 text-left font-bold whitespace-nowrap @min-[520px]/ratings:px-3'
const cell = 'px-2 whitespace-nowrap @min-[520px]/ratings:px-3'
const number = `${cell} text-right font-mono text-[13px] tabular-nums`
</script>

<template>
  <div
    class="@container/ratings min-w-0 flex-1 self-start border-ink bg-surface max-lg:-mx-4 max-lg:border-y-2 lg:max-h-full lg:overflow-y-auto lg:border-2"
  >
    <table class="w-full border-collapse text-sm">
      <thead
        class="border-b-2 border-ink bg-highlight font-mono text-[11px] lg:sticky lg:top-0 lg:z-1"
      >
        <tr>
          <th scope="col" :class="heading">Site</th>
          <th scope="col" :class="heading">État</th>
          <th
            scope="col"
            class="hidden @min-[760px]/ratings:table-cell"
            :class="heading"
          >
            Dernière lecture
          </th>
          <th
            scope="col"
            class="hidden text-right! @min-[1080px]/ratings:table-cell"
            :class="heading"
          >
            Films lus
          </th>
          <th
            scope="col"
            class="hidden text-right! @min-[1180px]/ratings:table-cell"
            :class="heading"
          >
            Durée
          </th>
          <th
            scope="col"
            class="hidden @min-[620px]/ratings:table-cell"
            :class="heading"
          >
            Prochaine
          </th>
          <th scope="col" class="text-right!" :class="heading">
            <span class="@min-[350px]/ratings:hidden">Notés</span
            ><span class="hidden @min-[350px]/ratings:inline">Films notés</span>
          </th>
          <th
            scope="col"
            class="hidden text-right! @min-[860px]/ratings:table-cell"
            :class="heading"
            title="Notes de spectateurs avec la répartition des votes"
          >
            Courbes
          </th>
          <th
            scope="col"
            class="hidden text-right! @min-[520px]/ratings:table-cell"
            :class="heading"
          >
            À vérifier
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in rows"
          :key="row.site.source"
          class="h-[60px] cursor-pointer border-line not-last:border-b"
          :class="
            row.site.source === open
              ? 'bg-[#dde7db] shadow-[inset_4px_0_0_var(--color-ink)]'
              : 'hover:bg-accent-soft'
          "
          @click="emit('open', row.site.source)"
        >
          <th scope="row" class="p-0 text-left">
            <button
              type="button"
              class="flex min-h-[59px] w-full cursor-pointer items-center gap-2 px-2 text-[15px] @min-[520px]/ratings:gap-3 @min-[520px]/ratings:px-3 font-bold focus-visible:ring-inset focus-visible:ring-offset-0"
              :aria-expanded="row.site.source === open"
              @click.stop="emit('open', row.site.source)"
            >
              <span class="grid size-7 shrink-0 place-items-center"
                ><img
                  :src="row.logo"
                  alt=""
                  class="max-h-7 max-w-full object-contain"
                ></span
              >
              {{ row.name }}
            </button>
          </th>
          <td :class="cell">
            <span
              class="flex items-center gap-2 font-semibold whitespace-nowrap"
            >
              <AdminSyncOverviewIcon :state="row.state.tone" label="" />
              <span
                :class="{ 'text-primary': row.state.tone === 'failed', 'text-muted': row.state.tone === 'empty' }"
                >{{
                  row.state.label
                }}</span
              >
            </span>
            <span
              v-if="row.state.cause"
              class="hidden pl-[23px] text-xs whitespace-nowrap text-primary @min-[620px]/ratings:block"
              >{{
                row.state.cause
              }}</span
            >
          </td>
          <td
            class="hidden font-mono text-[13px] tabular-nums @min-[760px]/ratings:table-cell"
            :class="cell"
          >
            {{ row.last }}
          </td>
          <td class="hidden @min-[1080px]/ratings:table-cell" :class="number">
            {{ row.read }}
          </td>
          <td class="hidden @min-[1180px]/ratings:table-cell" :class="number">
            {{ row.duration }}
          </td>
          <td
            class="hidden font-mono text-[13px] tabular-nums @min-[620px]/ratings:table-cell"
            :class="cell"
          >
            {{ row.next }}
          </td>
          <td :class="number">
            <b>{{ formatCount(row.site.films.rated) }}</b>
            <span class="hidden text-muted @min-[350px]/ratings:inline">
              / {{ formatCount(films) }}</span
            >
            <span
              class="mt-1 ml-auto block h-1.5 w-full max-w-40 bg-ink/10"
              aria-hidden="true"
              ><span
                class="block h-full bg-ink"
                :style="{ width: `${row.share}%` }"
              /></span
            >
          </td>
          <td class="hidden @min-[860px]/ratings:table-cell" :class="number">
            {{ row.splits }}
          </td>
          <td class="hidden @min-[520px]/ratings:table-cell" :class="number">
            <span :class="row.problems ? 'font-bold' : 'text-muted'">{{
              formatCount(row.problems)
            }}</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
