<script setup lang="ts">
import type { AdminLocalMovieGroup, AdminPendingMatch } from '~/types/api'
import { rankLocalMovieGroups } from '~/utils/adminLocalMovieGroups'
import { countLabel, percent } from '~/utils/adminTmdbReview'

// Existing groups whose title is close to the film under review.
const props = defineProps<{ match: AdminPendingMatch; disabled: boolean }>()
const emit = defineEmits<{ join: [group: AdminLocalMovieGroup] }>()
const { groups } = useAdminTmdbReview()

const near = computed(() =>
  rankLocalMovieGroups(groups.items.value, [props.match.source_title])
    .filter(({ score }) => score >= NEAR_TITLE_THRESHOLD)
    .slice(0, 6),
)
</script>

<template>
  <section class="px-4 py-3.5">
    <h2 class="font-mono text-xs font-bold">Regroupements proches</h2>
    <p v-if="!near.length" class="mt-2 text-sm text-muted">
      {{ groups.loaded.value ? 'Aucun à 60 % ou plus' : 'Chargement…' }}
    </p>
    <ul v-else class="mt-1 divide-y divide-zinc-300">
      <li
        v-for="{ group, title, score } in near"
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
          :disabled="disabled"
          @click="emit('join', group)"
        >
          Ajouter ici
          <span class="sr-only">: {{ title }}</span>
        </button>
      </li>
    </ul>
  </section>
</template>
