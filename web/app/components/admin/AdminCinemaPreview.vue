<script setup lang="ts">
import type { AdminTheater, ImageFocus } from '~/types/api'
import { CINEMA_HEADER } from '~/utils/adminCinemaFraming'
import { cinemaImagePosition } from '~/utils/cinemaImage'
import { cinemaLocation, formatCinemaCity } from '~/utils/cinemaLocation'
import { cinemaDisplayName } from '~/utils/cinemaSeo'
import { formatOptions } from '~/utils/formats'

/**
 * Header of the public cinema page, reduced to the room available. Keep it in
 * step with the header of pages/cinema/[slug].vue.
 */
const props = defineProps<{
  cinema: AdminTheater
  src: string
  focus: ImageFocus | null
  size: 'wide' | 'narrow'
}>()
const emit = defineEmits<{ ratio: [ratio: number] }>()

const { theaters } = useCinemaPreferences()
const box = useTemplateRef<HTMLElement>('box')
const header = useTemplateRef<HTMLElement>('header')
const scale = ref(0)
const height = ref<number>(CINEMA_HEADER[props.size].height)

const wide = computed(() => props.size === 'wide')
const location = computed(() => cinemaLocation(props.cinema))
const place = computed(() =>
  wide.value && location.value.address
    ? [location.value.address, location.value.locality]
        .filter(Boolean)
        .join(' ')
    : formatCinemaCity(props.cinema.city),
)
const technologies = computed(() => {
  const formats = theaters.value.find(
    ({ id }) => id === props.cinema.theater_id,
  )?.technologies
  return formatOptions.filter(
    (option) =>
      option.brand && formats?.some((format) => format === option.value),
  )
})
const position = computed(() =>
  cinemaImagePosition({
    url: '',
    width: 1,
    height: 1,
    focus: props.focus ?? undefined,
  }),
)

function measure() {
  if (!box.value || !header.value) return
  const { width } = CINEMA_HEADER[props.size]
  scale.value = box.value.clientWidth / width
  height.value = header.value.offsetHeight
  emit('ratio', width / height.value)
}

let observer: ResizeObserver | undefined
onMounted(() => {
  measure()
  observer = new ResizeObserver(measure)
  if (box.value) observer.observe(box.value)
  if (header.value) observer.observe(header.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <figure class="min-w-0">
    <figcaption class="mb-1.5 flex min-h-[18px] items-center text-xs font-bold">
      {{ wide ? 'Ordinateur' : 'Téléphone' }}
    </figcaption>
    <div class="border-2 border-ink">
      <div
        ref="box"
        class="overflow-hidden"
        :style="{ height: `${height * scale}px` }"
        aria-hidden="true"
        inert
      >
        <div
          ref="header"
          class="relative flex origin-top-left items-end overflow-hidden bg-[#f8f7f2]"
          :class="wide ? 'min-h-[380px] w-[1356px] p-8' : 'min-h-[240px] w-[339px] p-5'"
          :style="{ transform: `scale(${scale})` }"
        >
          <img
            :src="src"
            alt=""
            class="absolute inset-0 h-full w-full object-cover object-[center_40%]"
            :style="position"
          >
          <div
            class="relative w-full min-w-0 text-white"
            :class="{ 'pr-28': wide }"
          >
            <div
              class="absolute -top-10 bg-[linear-gradient(to_top,rgba(39,39,42,0.95)_0%,rgba(39,39,42,0.82)_calc(100%_-_4rem),transparent_100%)]"
              :class="wide ? '-inset-x-8 -bottom-8' : '-inset-x-5 -bottom-5'"
            />
            <div
              class="relative break-words font-black leading-[1.05] tracking-[-0.05em] [overflow-wrap:anywhere]"
              :class="wide ? 'text-[3.75rem]' : 'text-[2.125rem]'"
            >
              <TheaterName
                :name="cinemaDisplayName(cinema.name, cinema.city)"
                :provider="cinema.provider"
                :theater-id="cinema.theater_id"
                variant="hero"
                :hero-size="size"
                decorative
              />
            </div>
            <p
              v-if="place"
              class="relative mt-2 break-words text-base font-bold [overflow-wrap:anywhere]"
            >
              {{ place }}
            </p>
            <div
              v-if="technologies.length"
              class="relative mt-4 flex flex-wrap items-center gap-2"
            >
              <span
                v-for="technology in technologies"
                :key="technology.value"
                class="inline-flex min-h-9 max-w-full items-center border-2 border-ink bg-surface px-3 py-2 font-mono text-sm font-black text-ink"
              >
                <ShowtimeFormat :format="technology.value" decorative />
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </figure>
</template>
