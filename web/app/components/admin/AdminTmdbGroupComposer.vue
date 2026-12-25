<script setup lang="ts">
import { ExternalLink } from '@lucide/vue'
import type { AdminTmdbGroupDraft } from '~/composables/useAdminTmdbGroupDraft'
import type { AdminPendingMatch } from '~/types/api'
import {
  localMovieGroupTitle,
  MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES,
} from '~/utils/adminLocalMovieGroups'
import {
  reviewRuntime,
  countLabel,
  percent,
  providerLabel,
  reviewSourceKey,
  runtimeGap,
} from '~/utils/adminTmdbReview'

// Films to put together: which ones, and which gives its page to the group.
const props = defineProps<{ draft: AdminTmdbGroupDraft; disabled: boolean }>()

const { members, included, primary, primaryKey, target, similarities } =
  props.draft
const radioName = useId()

const title = computed(() =>
  target.value
    ? localMovieGroupTitle(target.value)
    : (primary.value?.source_title ?? members.value[0]?.source_title ?? ''),
)
const score = computed(() => {
  const scores = members.value.flatMap((match, index) =>
    included.value.includes(match) ? [similarities.value[index]!] : [],
  )
  return scores.length > 1 || target.value
    ? scores.reduce((sum, value) => sum + value, 0) / (scores.length || 1)
    : null
})
const gapWarning = computed(() => {
  const spread = props.draft.spread.value
  return spread !== null && spread >= MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES
    ? `Écart de durée : ${spread} min`
    : ''
})

function gap(match: AdminPendingMatch) {
  const value = runtimeGap(
    props.draft.runtime.value,
    match.source_runtime_minutes,
  )
  return value?.minutes ? value : null
}

const heading =
  'border-b-2 border-ink bg-highlight px-2 py-2 text-left font-mono text-xs font-bold'
const cell = 'px-2 py-1.5 align-middle'
</script>

<template>
  <header
    class="flex items-start justify-between gap-4 px-3 py-3 lg:px-4 lg:pb-2.5 min-[100rem]:px-5"
  >
    <div class="min-w-0">
      <h2
        class="editorial-heading [overflow-wrap:anywhere] tracking-[-0.05em] lg:text-2xl lg:leading-[1.05] min-[100rem]:text-[28px]"
      >
        {{ title }}
      </h2>
      <p class="mt-1.5 flex flex-wrap gap-x-3.5 gap-y-1 text-[13px]">
        <strong>{{
          target
            ? `Ajout à ${target.local_movie_id}`
            : members.length > 1
              ? 'Nouveau regroupement'
              : 'Sans regroupement'
        }}</strong>
        <span>{{ countLabel(included.length, 'film') }}</span>
        <strong v-if="gapWarning" class="text-primary">{{ gapWarning }}</strong>
      </p>
    </div>
    <span
      v-if="score !== null"
      class="shrink-0 border-2 border-ink bg-highlight px-1.5 font-mono text-[11.5px] font-bold whitespace-nowrap"
      >Similarité {{ percent(score) }}</span
    >
  </header>

  <div class="min-h-0 flex-1 lg:overflow-auto lg:overscroll-contain">
    <table
      class="w-full border-separate border-spacing-0 border-y-2 border-ink bg-surface text-[13px] max-lg:block"
    >
      <caption class="sr-only">
        Films à regrouper
      </caption>
      <thead class="max-lg:sr-only">
        <tr>
          <th scope="col" class="w-12 pl-4 min-[100rem]:pl-5" :class="heading">
            <span class="sr-only">Inclure</span>
          </th>
          <th scope="col" class="w-12" :class="heading">
            <span class="sr-only">Affiche</span>
          </th>
          <th scope="col" :class="heading">Film</th>
          <th
            scope="col"
            class="lg:w-[120px] min-[100rem]:w-[140px]"
            :class="heading"
          >
            Source
          </th>
          <th
            scope="col"
            class="lg:w-[110px] min-[100rem]:w-[180px]"
            :class="heading"
          >
            Identifiant
          </th>
          <th
            scope="col"
            class="lg:w-[125px] min-[100rem]:w-[140px]"
            :class="heading"
          >
            Durée
          </th>
          <th scope="col" class="w-[90px]" :class="heading">Similarité</th>
          <th scope="col" class="w-[110px]" :class="heading">Principale</th>
          <th scope="col" class="w-[76px]" :class="heading">
            <span class="sr-only">Fiche</span>
          </th>
        </tr>
      </thead>
      <tbody class="max-lg:block">
        <tr
          v-for="(match, index) in members"
          :key="reviewSourceKey(match)"
          class="max-lg:grid max-lg:grid-cols-[44px_44px_minmax(0,1fr)_auto] max-lg:items-center max-lg:border-b max-lg:border-zinc-300 max-lg:py-2 lg:[&:not(:last-child)>*]:border-b lg:[&:not(:last-child)>*]:border-zinc-300"
          :class="included.includes(match) ? '' : 'bg-canvas text-muted'"
        >
          <td
            class="pl-4 max-lg:row-span-3 max-lg:pl-3 min-[100rem]:pl-5"
            :class="cell"
          >
            <label class="grid min-h-9 w-6 cursor-pointer items-center">
              <span class="sr-only">Inclure {{ match.source_title }}</span>
              <AdminTmdbCheck
                type="checkbox"
                :checked="included.includes(match)"
                :disabled="disabled"
                @change="draft.toggle(match)"
              />
            </label>
          </td>
          <td class="max-lg:row-span-3" :class="cell">
            <AdminTmdbPoster
              :src="match.source_poster_url"
              sizes="27px"
              :icon-size="12"
              class="h-[38px] w-[27px] border"
            />
          </td>
          <td class="max-lg:col-span-2" :class="cell">
            <strong class="leading-tight [overflow-wrap:anywhere]">{{
              match.source_title
            }}</strong>
          </td>
          <td class="max-lg:py-0" :class="cell">
            {{ providerLabel(match.source_provider) }}
          </td>
          <td class="max-lg:hidden" :class="cell">
            <span
              class="block max-w-[180px] truncate text-muted"
              :title="match.source_movie_id"
              >{{
                match.source_movie_id
              }}</span
            >
          </td>
          <td class="whitespace-nowrap max-lg:py-0" :class="cell">
            {{ reviewRuntime(match.source_runtime_minutes) }}
            <strong
              v-if="gap(match)"
              class="px-1.5"
              :class="
                Math.abs(gap(match)!.minutes) >=
                MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES
                  ? 'bg-primary-soft text-primary'
                  : 'font-semibold text-muted'
              "
              >{{
                gap(match)!.label
              }}</strong
            >
          </td>
          <td class="tabular-nums max-lg:hidden" :class="cell">
            {{
              members.length > 1 || target ? percent(similarities[index]!) : '—'
            }}
          </td>
          <td class="max-lg:py-0" :class="cell">
            <label
              v-if="!target && included.includes(match) && included.length > 1"
              class="flex min-h-9 cursor-pointer items-center gap-2 max-lg:min-h-11"
            >
              <AdminTmdbCheck
                type="radio"
                :name="radioName"
                :checked="reviewSourceKey(match) === primaryKey"
                :disabled="disabled"
                @change="draft.setPrimary(match)"
              />
              <span
                :class="
                  reviewSourceKey(match) === primaryKey
                    ? 'font-semibold'
                    : 'lg:sr-only'
                "
                >Principale</span
              >
            </label>
          </td>
          <td class="max-lg:py-0" :class="cell">
            <a
              v-if="match.source_detail_url"
              :href="match.source_detail_url"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1 font-semibold text-accent hover:underline max-lg:min-h-11"
            >
              Fiche
              <ExternalLink :size="12" aria-hidden="true" />
              <span class="sr-only"
                >{{ providerLabel(match.source_provider) }}
                {{ match.source_title }}
                (nouvel onglet)</span
              >
            </a>
          </td>
        </tr>
      </tbody>
    </table>
    <slot />
  </div>
</template>
