<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import type { CityProgrammeMovie, CityProgrammeTheater } from '~/types/api'
import {
  arrondissement,
  citySessions,
  movieFacts,
  sessionBoxText,
  shortDay,
  soleVersion,
  theaterWithDistrict,
} from '~/utils/cityProgramme'
import { formatParisTime } from '~/utils/date'
import { sessionLabel } from '~/utils/nonFilm'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

// One film on a compact row: any week, or a day in a dense city. A rare film shows its sessions,
// a widely shown one opens on its cinemas.
// The blocks around the title are not <div>, see CityFilmBlock.
const props = defineProps<{
  film: CityProgrammeMovie
  theaters: ReadonlyMap<string, CityProgrammeTheater>
  citySlug: string
  /** The dates of the week; empty for a single day. */
  week: readonly string[]
  inCycle: boolean
  /** The cinema of the whole cycle, not repeated on small screens. */
  cycleTheaterId: string | null
  /** The city has one cinema, already named by the page. */
  singleCinema: boolean
  filmHref: string
  cinemaHref: (slug: string, date?: string) => string
  /** Loads every session of the film on one day. */
  loadDay: (movie: string, date: string) => Promise<CityProgrammeMovie | null>
}>()

const OPENED_THEATERS = 3
const STRIP_BOXES = 8

const panelId = useId()
const isWeek = computed(() => props.week.length > 0)
const sessions = computed(() => citySessions(props.film))
const cinemas = computed(() =>
  props.film.theaters.flatMap(({ id }) => props.theaters.get(id) ?? []),
)
const onlyCinema = computed(() =>
  cinemas.value.length === 1 ? cinemas.value[0] : undefined,
)
const facts = computed(() => movieFacts(props.film, props.inCycle).join(', '))
const version = computed(() => soleVersion(sessions.value, props.film.movie))
const smallFacts = computed(() =>
  [facts.value, version.value].filter(Boolean).join(', '),
)
const kind = computed(() =>
  sessionLabel(props.film.movie, props.film.advance_screening),
)
const count = computed(() => props.film.showtime_count)
const hours = computed(
  () =>
    `de ${formatParisTime(props.film.first_start_time)} à ${formatParisTime(props.film.last_start_time)}`,
)

// Small screens: one or two sessions stand on the right, more make a strip.
const listed = computed(() => props.film.detailed && !!onlyCinema.value)
const stacked = computed(() => listed.value && count.value <= 2)
const stripOpen = ref(false)
const strip = computed(() => {
  if (!listed.value || stacked.value) return []
  return stripOpen.value || sessions.value.length <= STRIP_BOXES
    ? sessions.value
    : sessions.value.slice(0, STRIP_BOXES - 1)
})
// Wide screens: a day shows up to three boxes, or two and the rest.
const dayBoxes = computed(() =>
  !props.film.detailed
    ? []
    : count.value <= 3
      ? sessions.value
      : sessions.value.slice(0, 2),
)
const weekDays = computed(() =>
  props.week.map((date) => ({
    date,
    count:
      props.film.days.find((day) => day.date === date)?.showtime_count ?? 0,
    sessions: sessions.value.filter(({ showtime }) => showtime.date === date),
  })),
)

// Detailed films open on what the page already has; others load one day.
const openedDate = ref<string | null>(null)
const loadedDay = shallowRef<CityProgrammeMovie | null>(null)
const loading = ref(false)
const failed = ref(false)
const isOpen = computed(() => openedDate.value !== null)
const openedFilm = computed(() =>
  props.film.detailed ? props.film : loadedDay.value,
)
const canOpen = computed(
  () => !listed.value || (!isWeek.value && count.value > 3),
)

async function open(date: string) {
  openedDate.value = date
  if (props.film.detailed || loadedDay.value?.days[0]?.date === date) return
  loading.value = true
  failed.value = false
  loadedDay.value = null
  try {
    const film = await props.loadDay(props.film.movie.slug, date)
    if (openedDate.value === date) loadedDay.value = film
  } catch {
    if (openedDate.value === date) failed.value = true
  } finally {
    if (openedDate.value === date) loading.value = false
  }
}
function toggle(date?: string) {
  const target = date ?? props.film.days[0]?.date
  if (!target || (isOpen.value && (!date || openedDate.value === date))) {
    openedDate.value = null
    loading.value = false
    return
  }
  void open(target)
}

function boxText(session: (typeof sessions.value)[number]) {
  return sessionBoxText(session.showtime, props.film.movie)
}
const hasMixedVersions = computed(
  () =>
    !version.value &&
    sessions.value.some((session) => boxText(session).version),
)
const openLabel = computed(
  () =>
    `${isOpen.value ? 'Masquer' : 'Voir'} les cinémas et les séances de ${props.film.movie.title}`,
)
</script>

<template>
  <li class="border-t border-[#d4d4d8] first:border-t-0">
    <section
      class="px-3 py-2.5 lg:px-[18px]"
      :class="isOpen ? 'bg-[#fff3c4]' : undefined"
    >
      <section
        class="grid grid-cols-[42px_minmax(0,1fr)_78px] items-center gap-x-[11px] lg:gap-x-4"
        :class="[
          isWeek && 'lg:gap-x-3.5',
          singleCinema
            ? isWeek
              ? 'lg:grid-cols-[46px_minmax(0,1fr)_520px]'
              : 'lg:grid-cols-[46px_minmax(0,1.25fr)_minmax(0,1.45fr)]'
            : isWeek
              ? 'lg:grid-cols-[46px_minmax(0,1fr)_138px_520px]'
              : 'lg:grid-cols-[46px_minmax(0,1.25fr)_minmax(0,0.95fr)_minmax(0,1.45fr)]'
        ]"
      >
        <div
          class="relative h-[63px] w-[42px] border-2 border-ink bg-[#e4e4e7] lg:h-[69px] lg:w-[46px]"
        >
          <PosterImage
            :src="film.poster_url"
            :alt="`Affiche de ${film.movie.title}`"
            sizes="46px"
            class="size-full"
            image-class="size-full object-cover"
            fallback-variant="icon-only"
            fallback-class="text-muted/60"
            :fallback-icon-size="18"
            :fallback-text="null"
          />
          <WatchedBadge :slug="film.movie.slug" />
          <PosterScore :slug="film.movie.slug" small />
        </div>

        <header
          class="min-w-0"
          :class="strip.length ? 'max-lg:col-span-2' : undefined"
        >
          <h3 class="text-base leading-tight font-[800] break-words">
            <NuxtLink
              :to="filmHref"
              class="underline decoration-2 underline-offset-[3px] hover:text-primary"
              >{{
                film.movie.title
              }}</NuxtLink
            >
          </h3>
          <p
            v-if="kind"
            class="mt-1 inline-block bg-ink px-1.5 py-0.5 text-[10px] font-extrabold text-white"
          >
            {{ kind }}
          </p>
          <p
            v-if="facts"
            class="mt-1 hidden text-[12.5px] leading-snug font-semibold text-[#52525b] lg:block"
          >
            {{ facts }}
          </p>
          <p
            v-if="smallFacts"
            class="mt-[3px] text-[13px] leading-snug font-semibold text-[#52525b] lg:hidden"
          >
            {{ smallFacts }}
          </p>
          <p
            v-if="!singleCinema && (!onlyCinema || onlyCinema.id !== cycleTheaterId)"
            class="mt-[3px] text-[13px] leading-snug font-extrabold lg:hidden"
          >
            <NuxtLink
              v-if="onlyCinema"
              :to="cinemaHref(onlyCinema.slug, isWeek ? undefined : film.days[0]?.date)"
              class="hover:text-primary"
              >{{
                theaterWithDistrict({ ...onlyCinema, name: theaterDisplayName(onlyCinema) })
              }}</NuxtLink
            ><template v-else>{{ cinemas.length }} cinémas</template>
          </p>
        </header>

        <!-- Small screens: sessions on the right, or what opens them. -->
        <ul v-if="stacked" class="grid gap-1.5 lg:hidden">
          <li v-for="session in sessions" :key="session.showtime.id">
            <CityShowtimeBox
              v-if="onlyCinema"
              :session="session"
              :film="film"
              :theater="onlyCinema"
              :city-slug="citySlug"
              :size="isWeek ? 'dated' : 'narrow'"
              :show-version="hasMixedVersions"
            />
          </li>
        </ul>
        <button
          v-else-if="!strip.length"
          type="button"
          class="grid h-11 w-[78px] place-content-center border-2 border-ink text-center leading-tight lg:hidden"
          :class="isOpen ? 'bg-ink text-white' : 'bg-[#f1efe8]'"
          :aria-expanded="isOpen"
          :aria-controls="panelId"
          :aria-label="openLabel"
          @click="toggle()"
        >
          <b class="text-base leading-none font-black">{{ count }}</b>
          <small class="text-[11px] font-bold"
            >séance{{ count > 1 ? 's' : '' }}</small
          >
        </button>

        <!-- Wide screens: the cinema, then the sessions. -->
        <p
          v-if="!singleCinema"
          class="hidden text-sm leading-tight font-extrabold lg:block"
        >
          <template v-if="cinemas.length <= 2">
            <template v-for="(cinema, index) in cinemas" :key="cinema.id"
              ><template v-if="index"> et </template
              ><NuxtLink
                :to="cinemaHref(cinema.slug, isWeek ? undefined : film.days[0]?.date)"
                class="hover:text-primary hover:underline"
                >{{
                  theaterDisplayName(cinema)
                }}</NuxtLink
              ></template
            >
            <small
              v-if="onlyCinema && arrondissement(onlyCinema.postal_code)"
              class="mt-0.5 block text-xs font-bold text-muted"
              >{{
                arrondissement(onlyCinema.postal_code)
              }}</small
            >
          </template>
          <template v-else>{{ cinemas.length }} cinémas</template>
        </p>

        <ul
          v-if="isWeek"
          class="hidden grid-cols-7 items-start gap-[5px] self-start pt-3 lg:grid"
          :aria-label="`Séances de ${film.movie.title} par jour`"
        >
          <li v-for="day in weekDays" :key="day.date" class="grid gap-[5px]">
            <span
              v-if="day.count === 0"
              class="grid h-[42px] place-items-center text-[#a1a1aa]"
              aria-hidden="true"
              >–</span
            >
            <template v-else-if="film.detailed && day.count <= 2">
              <template
                v-for="session in day.sessions"
                :key="session.showtime.id"
              >
                <CityShowtimeBox
                  v-if="theaters.get(session.theaterId)"
                  :session="session"
                  :film="film"
                  :theater="theaters.get(session.theaterId)!"
                  :city-slug="citySlug"
                  size="column"
                />
              </template>
            </template>
            <button
              v-else
              type="button"
              class="grid h-[42px] place-content-center border-2 border-ink text-center leading-tight hover:bg-highlight focus-visible:outline-3 focus-visible:outline-accent"
              :class="openedDate === day.date ? 'bg-ink text-white hover:text-ink' : 'bg-[#f1efe8]'"
              :aria-expanded="openedDate === day.date"
              :aria-controls="panelId"
              :aria-label="`${day.count} séances de ${film.movie.title}, ${shortDay(day.date)}`"
              @click="toggle(day.date)"
            >
              <b class="text-sm font-black">{{ day.count }}</b>
              <small class="text-[10px] font-bold"
                >séance{{ day.count > 1 ? 's' : '' }}</small
              >
            </button>
          </li>
        </ul>
        <div v-else class="hidden items-center gap-3 lg:flex">
          <ul v-if="dayBoxes.length" class="flex min-w-0 grow gap-2">
            <li
              v-for="session in dayBoxes"
              :key="session.showtime.id"
              class="w-[102px]"
            >
              <CityShowtimeBox
                v-if="theaters.get(session.theaterId)"
                :session="session"
                :film="film"
                :theater="theaters.get(session.theaterId)!"
                :city-slug="citySlug"
              />
            </li>
            <li v-if="count > dayBoxes.length" class="w-[102px]">
              <button
                type="button"
                class="h-[50px] w-full border-2 border-ink bg-[#f1efe8] text-xs font-extrabold hover:bg-highlight"
                :aria-expanded="isOpen"
                :aria-controls="panelId"
                :aria-label="openLabel"
                @click="toggle()"
              >
                {{ isOpen ? 'Réduire' : `+${count - dayBoxes.length} séances` }}
              </button>
            </li>
          </ul>
          <button
            v-if="canOpen"
            type="button"
            class="flex min-h-11 items-center justify-between gap-3 text-left focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accent"
            :class="dayBoxes.length ? 'w-6 shrink-0' : 'grow'"
            :aria-expanded="isOpen"
            :aria-controls="panelId"
            :aria-label="openLabel"
            @click="toggle()"
          >
            <span
              v-if="!dayBoxes.length"
              class="text-sm leading-tight font-extrabold"
              >{{ count }}
              séances<small class="mt-0.5 block text-xs font-bold text-muted">{{
                hours
              }}</small></span
            >
            <ChevronDown
              :size="24"
              :stroke-width="3"
              class="shrink-0 transition-transform motion-reduce:transition-none"
              :class="isOpen ? 'rotate-180' : undefined"
              aria-hidden="true"
            />
          </button>
        </div>
      </section>

      <ul
        v-if="strip.length && onlyCinema"
        class="mt-[9px] grid grid-cols-[repeat(auto-fill,78px)] justify-between gap-y-1.5 sm:justify-start sm:gap-x-1.5 lg:hidden"
        :aria-label="`Séances de ${film.movie.title}`"
      >
        <li v-for="session in strip" :key="session.showtime.id">
          <CityShowtimeBox
            :session="session"
            :film="film"
            :theater="onlyCinema"
            :city-slug="citySlug"
            :size="isWeek ? 'dated' : 'narrow'"
            :show-version="hasMixedVersions"
          />
        </li>
        <li v-if="strip.length < count">
          <button
            type="button"
            class="grid h-11 w-[78px] place-content-center border-2 border-ink bg-[#f1efe8] text-center leading-tight"
            :aria-label="`Voir les ${count - strip.length} autres séances de ${film.movie.title}`"
            @click="stripOpen = true"
          >
            <b class="text-base leading-none font-black"
              >+{{ count - strip.length }}</b
            >
            <small class="text-[11px] font-bold">séances</small>
          </button>
        </li>
      </ul>
    </section>

    <div
      v-if="isOpen"
      :id="panelId"
      class="border-t-2 border-ink bg-surface"
      :aria-busy="loading"
    >
      <!-- A widely shown film opens one day of the week at a time. -->
      <div
        v-if="isWeek && !film.detailed"
        class="flex gap-1.5 overflow-x-auto border-b border-[#d4d4d8] px-3 py-2.5 lg:hidden"
        role="group"
        :aria-label="`Jour des séances de ${film.movie.title}`"
      >
        <button
          v-for="day in film.days"
          :key="day.date"
          type="button"
          class="h-11 shrink-0 border-2 border-ink px-2.5 text-[13px] font-extrabold"
          :class="openedDate === day.date ? 'bg-ink text-white' : 'bg-surface'"
          :aria-pressed="openedDate === day.date"
          @click="open(day.date)"
        >
          {{ shortDay(day.date) }}
        </button>
      </div>
      <div v-if="loading" class="grid gap-2 p-3.5 sm:p-[18px]" role="status">
        <span class="sr-only">Chargement des séances…</span>
        <div class="skeleton h-[50px]" aria-hidden="true" />
        <div class="skeleton h-[50px]" aria-hidden="true" />
      </div>
      <p
        v-else-if="failed || !openedFilm"
        class="p-3.5 text-sm font-bold sm:p-[18px]"
        role="alert"
      >
        Impossible de charger les séances.
        <button
          type="button"
          class="underline decoration-2 underline-offset-4"
          @click="openedDate && open(openedDate)"
        >
          Réessayer
        </button>
      </p>
      <CityFilmTheaters
        v-else
        :key="openedDate ?? ''"
        :film="openedFilm"
        :theaters="theaters"
        :city-slug="citySlug"
        :dated="isWeek && film.detailed"
        :limit="OPENED_THEATERS"
        :hide-names="singleCinema"
        :cinema-href="cinemaHref"
      />
    </div>
  </li>
</template>
