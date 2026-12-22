<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import type { CinemaDirectoryIndex } from '~/utils/cinemaDirectoryIndex'
import { cinemaDirectoryListing } from '~/utils/cinemaDirectoryListing'

const props = defineProps<{ index: CinemaDirectoryIndex }>()
const regions = computed(() => cinemaDirectoryListing(props.index))

// Over two thousand links: plain anchors with one shared handler instead of as
// many NuxtLink instances. Modified clicks keep their browser behaviour.
function followLink(event: MouseEvent) {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey ||
    !(event.target instanceof Element)
  )
    return
  const path = event.target.closest('a')?.getAttribute('href')
  if (!path) return
  event.preventDefault()
  void navigateTo(path)
}
</script>

<template>
  <section class="mt-14" aria-labelledby="listing-title">
    <h2 id="listing-title" class="editorial-heading text-2xl">
      Toutes les villes et leurs cinémas
    </h2>
    <div
      class="mt-4 border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] [&_a]:inline-block [&_a]:py-1 [&_a]:underline [&_a]:decoration-line-hover [&_a]:underline-offset-4 [&_a:hover]:text-primary [&_a:hover]:decoration-current"
      @click="followLink"
    >
      <details
        v-for="region in regions"
        :key="region.slug"
        class="group border-ink not-first:border-t-2"
      >
        <summary
          class="flex min-h-12 cursor-pointer list-none items-center gap-3 px-4 py-2 font-extrabold hover:bg-highlight sm:px-5 [&::-webkit-details-marker]:hidden"
        >
          <span class="min-w-0 flex-1">{{ region.name }}</span>
          <span class="shrink-0 text-sm font-semibold text-muted"
            >{{ region.count }}
            cinéma{{ region.count > 1 ? 's' : '' }}</span
          >
          <ChevronDown
            :size="18"
            class="shrink-0 group-open:rotate-180"
            aria-hidden="true"
          />
        </summary>
        <div class="border-t-2 border-ink px-4 pt-1 pb-6 sm:px-5">
          <template
            v-for="department in region.departments"
            :key="department.code"
          >
            <h3 class="mt-5 font-black">{{ department.label }}</h3>
            <ul class="mt-1 gap-x-10 text-sm sm:columns-2 lg:columns-3">
              <li
                v-for="city in department.cities"
                :key="city.path"
                class="break-inside-avoid py-1"
              >
                <a :href="city.path" class="font-extrabold">{{ city.name }}</a>
                <ul class="pl-3 font-semibold">
                  <li v-for="theater in city.theaters" :key="theater.path">
                    <a :href="theater.path">{{ theater.name }}</a>
                  </li>
                </ul>
              </li>
            </ul>
          </template>
        </div>
      </details>
    </div>
  </section>
</template>
