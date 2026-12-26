<script setup lang="ts">
import type { ImageFocus } from '~/types/api'
import {
  CINEMA_HEADER,
  DEFAULT_CINEMA_FOCUS,
  focusAt,
  moveFocus,
  visibleFrame,
} from '~/utils/adminCinemaFraming'

/** The whole photo, with the part each header shows and its framing point. */
const props = defineProps<{
  src: string
  width: number
  height: number
  focus: ImageFocus | null
  /** Shape of the phone header, taller for a long name. */
  phoneRatio: number
  narrow: boolean
  disabled: boolean
}>()
const emit = defineEmits<{
  focus: [focus: ImageFocus]
  error: []
}>()

const HANDLE_INSET = 16
const photo = useTemplateRef<HTMLElement>('photo')
const dragging = ref(false)
const point = computed(() => props.focus ?? DEFAULT_CINEMA_FOCUS)
const ratio = computed(() => props.width / props.height)

function frameStyle(boxRatio: number) {
  const frame = visibleFrame(ratio.value, boxRatio, point.value)
  return {
    left: `${frame.left}%`,
    top: `${frame.top}%`,
    width: `${frame.width}%`,
    height: `${frame.height}%`,
  }
}
const wideFrame = computed(() =>
  frameStyle(CINEMA_HEADER.wide.width / CINEMA_HEADER.wide.height),
)
const phoneFrame = computed(() => frameStyle(props.phoneRatio))
const handle = computed(() => ({
  left: `calc(${HANDLE_INSET}px + (100% - ${2 * HANDLE_INSET}px) * ${point.value.x / 100})`,
  top: `calc(${HANDLE_INSET}px + (100% - ${2 * HANDLE_INSET}px) * ${point.value.y / 100})`,
}))
const size = computed(() =>
  props.narrow
    ? { width: `min(100cqw, 60dvh * ${ratio.value})` }
    : { width: `min(100cqw, 100cqh * ${ratio.value})` },
)

function follow(event: PointerEvent) {
  if (!photo.value) return
  emit(
    'focus',
    focusAt(
      event.clientX,
      event.clientY,
      photo.value.getBoundingClientRect(),
      HANDLE_INSET,
    ),
  )
}

function start(event: PointerEvent) {
  if (props.disabled || event.button !== 0) return
  // Without this, the browser would drag the photo itself.
  event.preventDefault()
  photo.value?.setPointerCapture(event.pointerId)
  dragging.value = true
  photo.value?.querySelector<HTMLElement>('[role="slider"]')?.focus()
  follow(event)
}

function onKeydown(event: KeyboardEvent) {
  if (props.disabled || event.ctrlKey || event.metaKey || event.altKey) return
  const moved = moveFocus(point.value, event.key, event.shiftKey)
  if (!moved) return
  event.preventDefault()
  emit('focus', moved)
}
</script>

<template>
  <div
    class="border-2 border-ink bg-[#e8e6df]"
    :class="narrow ? '[container-type:inline-size]' : 'min-h-0 flex-1 [container-type:size]'"
  >
    <div class="flex h-full items-center justify-center">
      <div
        ref="photo"
        class="relative touch-none overflow-hidden select-none"
        :class="disabled ? '' : dragging ? 'cursor-grabbing' : 'cursor-crosshair'"
        :style="{ ...size, aspectRatio: String(ratio) }"
        @pointerdown="start"
        @pointermove="dragging && follow($event)"
        @pointerup="dragging = false"
        @pointercancel="dragging = false"
      >
        <img
          :src="src"
          alt=""
          draggable="false"
          class="absolute inset-0 h-full w-full"
          @error="emit('error')"
        >
        <div
          class="pointer-events-none absolute border-2 border-white shadow-[0_0_0_9999px_rgba(39,39,42,0.55)]"
          :style="wideFrame"
          aria-hidden="true"
        >
          <span
            class="absolute bottom-0 left-0 bg-white px-1.5 font-mono text-[10px] leading-[14px] font-bold text-ink"
            >Ordinateur</span
          >
        </div>
        <div
          class="pointer-events-none absolute border-2 border-dashed border-[#ffc930]"
          :style="phoneFrame"
          aria-hidden="true"
        >
          <span
            class="absolute right-0 bottom-0 bg-[#ffc930] px-1.5 font-mono text-[10px] leading-[14px] font-bold text-ink"
            >Téléphone</span
          >
        </div>
        <div
          role="slider"
          :tabindex="disabled ? -1 : 0"
          aria-label="Point de cadrage"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="point.y"
          :aria-valuetext="`${point.x} % depuis la gauche, ${point.y} % depuis le haut`"
          :aria-disabled="disabled"
          class="absolute grid size-8 -translate-1/2 place-items-center rounded-full border-[3px] border-white bg-ink/25 shadow-[0_0_0_2px_#27272a] focus-visible:ring-4"
          :class="disabled ? '' : dragging ? 'cursor-grabbing' : 'cursor-grab'"
          :style="handle"
          @keydown="onKeydown"
        >
          <span
            class="size-1.5 rounded-full bg-white shadow-[0_0_0_1px_#27272a]"
          />
        </div>
      </div>
    </div>
  </div>
</template>
