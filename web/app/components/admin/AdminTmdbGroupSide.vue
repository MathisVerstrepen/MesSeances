<script setup lang="ts">
import { Search } from '@lucide/vue'
import type { AdminTmdbGroupDraft } from '~/composables/useAdminTmdbGroupDraft'
import type { AdminLocalMovieGroup, AdminPendingMatch } from '~/types/api'
import {
  reviewRuntime,
  countLabel,
  formatCount,
  percent,
  providerLabel,
  reviewSourceKey,
} from '~/utils/adminTmdbReview'
import { normalizeLocalMovieTitle } from '~/utils/adminLocalMovieGroups'

// Other films and existing groups the drafted films may belong with.
const props = defineProps<{ draft: AdminTmdbGroupDraft; disabled: boolean }>()
const emit = defineEmits<{
  add: [match: AdminPendingMatch]
  join: [group: AdminLocalMovieGroup]
}>()

const { groups, queue } = useAdminTmdbReview()
const { nearFilms, rankedGroups, included } = props.draft
const search = ref('')
const searchId = useId()
const input = useTemplateRef<HTMLInputElement>('input')

const shownGroups = computed(() => {
  const text = normalizeLocalMovieTitle(search.value)
  const available = rankedGroups.value.filter(
    ({ group }) =>
      !queue.jobByKey.value.has(reviewGroupKey(group.local_movie_id)),
  )
  if (!text) return available.slice(0, 5)
  return available
    .filter(
      ({ group, sortTitle }) =>
        sortTitle.includes(text) ||
        normalizeLocalMovieTitle(group.local_movie_id).includes(text) ||
        group.members.some((member) =>
          normalizeLocalMovieTitle(member.source_title).includes(text),
        ),
    )
    .slice(0, 20)
})

defineExpose({ focus: () => input.value?.focus({ preventScroll: true }) })
</script>

<template>
  <section class="border-b-2 border-ink px-4 py-3.5">
    <h2 class="font-mono text-xs font-bold">Autres films proches</h2>
    <p v-if="!nearFilms.length" class="mt-2 text-sm text-muted">
      Aucun à 60 % ou plus
    </p>
    <ul v-else class="mt-1 divide-y divide-zinc-300">
      <li
        v-for="{ source, score } in nearFilms"
        :key="reviewSourceKey(source)"
        class="grid grid-cols-[36px_minmax(0,1fr)_auto] items-center gap-2.5 py-1.5 text-[13px]"
      >
        <AdminTmdbPoster
          :src="source.source_poster_url"
          sizes="36px"
          class="w-9 border"
        />
        <div class="min-w-0">
          <strong class="block leading-tight [overflow-wrap:anywhere]">{{
            source.source_title
          }}</strong>
          <span class="text-xs text-muted"
            >{{ providerLabel(source.source_provider) }}
            ·
            {{ reviewRuntime(source.source_runtime_minutes) }}
            ·
            {{ percent(score) }}</span
          >
        </div>
        <button
          type="button"
          class="editorial-button-outline px-2.5 lg:min-h-[34px] lg:py-1"
          :disabled="disabled"
          @click="emit('add', source)"
        >
          Ajouter
          <span class="sr-only">{{ source.source_title }}</span>
        </button>
      </li>
    </ul>
  </section>

  <section class="px-4 py-3.5">
    <h2 class="font-mono text-xs font-bold">
      <label :for="searchId">Regroupements existants</label>
    </h2>
    <div class="relative mt-2.5">
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
        aria-hidden="true"
      />
      <input
        :id="searchId"
        ref="input"
        v-model="search"
        type="search"
        autocomplete="off"
        :placeholder="`Chercher parmi ${formatCount(groups.items.value.length)}`"
        class="editorial-field pl-9 lg:min-h-10"
      >
    </div>
    <p v-if="groups.error.value" class="mt-3 text-sm text-primary" role="alert">
      {{ groups.error.value }}
      <button
        type="button"
        class="cursor-pointer font-bold underline"
        @click="groups.refresh()"
      >
        Réessayer
      </button>
    </p>
    <p
      v-else-if="groups.loaded.value && !shownGroups.length"
      class="mt-3 text-sm text-muted"
    >
      Aucun regroupement
    </p>
    <ul class="mt-1 divide-y divide-zinc-300">
      <li
        v-for="{ group, title, score } in shownGroups"
        :key="group.local_movie_id"
        class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-2.5 py-1.5 text-[13px]"
      >
        <div class="min-w-0">
          <strong class="block leading-tight [overflow-wrap:anywhere]">{{
            title
          }}</strong>
          <span class="text-xs text-muted"
            >{{ group.local_movie_id }}
            ·
            {{ countLabel(group.members.length, 'film') }}</span
          >
        </div>
        <span class="font-mono text-xs font-bold tabular-nums">{{
          percent(score)
        }}</span>
        <button
          type="button"
          class="editorial-button-outline px-2.5 lg:min-h-[34px] lg:py-1"
          :disabled="disabled || !included.length"
          @click="emit('join', group)"
        >
          Ajouter ici
          <span class="sr-only">: {{ title }}</span>
        </button>
      </li>
    </ul>
  </section>
</template>
