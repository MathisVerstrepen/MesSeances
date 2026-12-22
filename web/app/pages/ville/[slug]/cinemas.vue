<script setup lang="ts">
import { SHARED_THEATERS_QUERY_KEY } from '~/utils/sharedTheaterSelection'

// The directory of a city's cinemas merged into the page of the city. Old
// links only keep the cinemas they shared, not the old search or sort.
definePageMeta({
  middleware: [
    (to) => {
      const slug = Array.isArray(to.params.slug)
        ? to.params.slug[0]
        : to.params.slug
      const shared = to.query[SHARED_THEATERS_QUERY_KEY]
      return navigateTo(
        {
          path: `/ville/${encodeURIComponent(slug ?? '')}`,
          query: shared ? { [SHARED_THEATERS_QUERY_KEY]: shared } : {},
        },
        { redirectCode: 301, replace: true },
      )
    },
  ],
})
</script>

<template>
  <main />
</template>
