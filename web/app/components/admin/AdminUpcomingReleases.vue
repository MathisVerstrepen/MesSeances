<script setup lang="ts">
import type { AdminUpcomingMovie } from '~/types/api'
import { rowReleases, shortDate } from '~/utils/adminUpcomingView'

// French dates of a film on two lines at most: what comes out of cinemas on
// the release day or before it stands out.
const props = defineProps<{ movie: AdminUpcomingMovie; today: string }>()
const releases = computed(() => rowReleases(props.movie))
</script>

<template>
  <p class="line-clamp-2 text-xs leading-[18px]">
    <span v-if="movie.assessment_status === 'pending'" class="text-zinc-600"
      >Évalué à la prochaine synchronisation</span
    >
    <template v-for="(release, index) in releases" :key="index"
      ><span
        class="mr-3"
        :class="
          release.early
            ? 'text-primary'
            : release.theatrical
              ? 'text-ink'
              : 'text-zinc-600'
        "
        ><b
          class="font-mono text-[11px] font-bold"
          :class="release.early ? 'border border-primary bg-primary-soft px-[3px]' : ''"
          >{{
            release.label
          }}</b
        >{{ release.dated ? ` ${shortDate(release.date, today)}` : ''
        }}<template v-if="release.note.length"
          >{{ ' '
          }}<template v-for="(part, place) in release.note" :key="place"
            ><mark
              v-if="part.signal"
              class="bg-primary-soft px-0.5 font-bold text-primary"
              >{{
                part.text
              }}</mark
            ><template v-else>{{ part.text }}</template></template
          ></template
        ></span
      >{{ ' ' }}</template
    >
  </p>
</template>
