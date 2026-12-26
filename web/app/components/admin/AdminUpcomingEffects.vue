<script setup lang="ts">
import type { SiteEffect } from '~/utils/adminUpcomingView'

// What each decision changes on the public site.
defineProps<{
  effects: readonly SiteEffect[]
  kept: string
  excluded: string
}>()
</script>

<template>
  <table class="w-full border-t-2 border-ink text-[13px]">
    <thead>
      <tr class="border-b border-zinc-300 font-mono text-xs">
        <th scope="col" class="pt-2.5 pb-1 text-left">Sur le site</th>
        <th scope="col" class="w-24 pt-2.5 pb-1 text-center">{{ kept }}</th>
        <th scope="col" class="w-[72px] pt-2.5 pb-1 text-center">
          {{ excluded }}
        </th>
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="effect in effects"
        :key="effect.label"
        class="border-b border-zinc-300 last:border-b-0"
      >
        <th scope="row" class="py-1 pr-2 text-left font-normal">
          {{ effect.label }}
          <span v-if="effect.detail" class="text-zinc-600"
            >({{ effect.detail }})</span
          >
        </th>
        <td class="py-1 text-center">{{ effect.kept }}</td>
        <td
          class="py-1 text-center whitespace-nowrap"
          :class="effect.removed ? 'font-bold text-primary' : ''"
        >
          {{ effect.excluded }}
        </td>
      </tr>
    </tbody>
  </table>
</template>
