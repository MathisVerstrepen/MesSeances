<script setup lang="ts">
import { LoaderCircle, LocateFixed } from '@lucide/vue'
import type { NearbyTheaterSelection } from '~/composables/useNearbyTheaterSelection'
import { formatPositionAccuracy } from '~/utils/theaterDistance'

defineProps<{ nearby: NearbyTheaterSelection }>()
</script>

<template>
  <div
    v-if="nearby.available.value"
    class="mt-4 border-2 border-ink bg-surface px-4 py-3 shadow-[4px_4px_0_#27272a] sm:mt-5"
  >
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center">
      <LocateFixed
        :size="22"
        class="hidden shrink-0 sm:block"
        :class="nearby.active.value ? 'text-primary' : 'text-ink'"
        aria-hidden="true"
      />
      <p class="min-w-0 flex-1 text-sm leading-snug font-bold" role="status">
        <template v-if="nearby.active.value">
          Autour de vous : cinémas à moins de {{ nearby.radiusKm }} km, du plus
          proche au plus loin.
          <span
            class="mt-0.5 block font-mono text-[0.68rem] font-bold tracking-[0.06em] text-muted uppercase"
            >{{
              formatPositionAccuracy(nearby.accuracyMeters.value)
            }}</span
          >
        </template>
        <template v-else-if="nearby.noneNearby.value">
          Aucun cinéma à moins de {{ nearby.radiusKm }} km de votre position :
          séances dans toute la France.
        </template>
        <template v-else-if="nearby.status.value === 'requesting'">
          Recherche de votre position…
          <span
            v-if="nearby.slow.value"
            class="block text-sm font-semibold text-muted"
            >Votre appareil met du temps à répondre, nouvelle tentative en
            cours…</span
          >
        </template>
        <template v-else>
          Aucun cinéma choisi : séances dans toute la France.
        </template>
      </p>
      <button
        v-if="nearby.active.value || nearby.noneNearby.value"
        type="button"
        class="editorial-button-outline w-full shrink-0 sm:w-auto"
        @click="nearby.stop()"
      >
        Toute la France
      </button>
      <button
        v-else
        type="button"
        class="editorial-button w-full shrink-0 sm:w-auto"
        :disabled="nearby.status.value === 'requesting'"
        :aria-busy="nearby.status.value === 'requesting'"
        @click="nearby.start()"
      >
        <LoaderCircle
          v-if="nearby.status.value === 'requesting'"
          :size="17"
          class="animate-spin motion-reduce:animate-none"
          aria-hidden="true"
        />
        <LocateFixed v-else :size="17" aria-hidden="true" />
        {{
          nearby.status.value === 'requesting' ? 'Localisation…' : 'Autour de moi'
        }}
      </button>
    </div>
    <p
      v-if="nearby.error.value"
      class="editorial-alert mt-3 p-3 font-bold"
      role="alert"
    >
      {{ nearby.error.value }}
    </p>
  </div>
</template>
