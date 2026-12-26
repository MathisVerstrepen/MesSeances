<script setup lang="ts">
// Attribution required by the map data.
const credits = [
  { label: 'OpenFreeMap', href: 'https://openfreemap.org' },
  { label: '© OpenMapTiles', href: 'https://openmaptiles.org' },
  {
    label: '© OpenStreetMap',
    href: 'https://www.openstreetmap.org/copyright',
  },
]
</script>

<template>
  <p class="flex flex-wrap gap-x-1.5 text-[11px] text-muted">
    <a
      v-for="credit in credits"
      :key="credit.label"
      :href="credit.href"
      target="_blank"
      rel="noopener noreferrer"
      class="hover:text-ink hover:underline"
      >{{
        credit.label
      }}</a
    >
  </p>
</template>
