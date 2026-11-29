<script setup lang="ts">
// Announces a loading state immediately to assistive technology, but reveals
// the visual skeleton only after a short delay so fast responses never flash.
// The placeholder keeps its layout while hidden to avoid layout shifts.
const props = withDefaults(
  defineProps<{
    label: string
    delay?: number
  }>(),
  { delay: 250 },
)

const revealed = ref(props.delay <= 0)
let timer: ReturnType<typeof setTimeout> | undefined

onMounted(() => {
  if (revealed.value) return
  timer = setTimeout(() => {
    revealed.value = true
  }, props.delay)
})

onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div role="status" aria-live="polite">
    <span class="sr-only">{{ label }}</span>
    <div aria-hidden="true" :class="revealed ? undefined : 'invisible'">
      <slot />
    </div>
  </div>
</template>
