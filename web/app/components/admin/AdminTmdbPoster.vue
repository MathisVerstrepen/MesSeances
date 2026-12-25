<script setup lang="ts">
// Poster framed as elsewhere on the page. A list of posters is decorative: the
// title is written next to each.
withDefaults(
  defineProps<{
    src?: string | null
    alt?: string
    sizes: string
    iconSize?: number
  }>(),
  { src: null, alt: '', iconSize: 14 },
)
</script>

<template>
  <PosterImage
    :src="src"
    :alt="alt"
    :sizes="sizes"
    fallback-variant="icon-only"
    :fallback-text="null"
    :fallback-icon-size="iconSize"
    fallback-class="text-line-hover"
    image-class="size-full object-cover"
    class="aspect-[2/3] shrink-0 overflow-hidden border-ink bg-canvas"
  />
</template>
