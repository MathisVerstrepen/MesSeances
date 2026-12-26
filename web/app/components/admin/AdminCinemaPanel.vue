<script setup lang="ts">
import { ExternalLink } from '@lucide/vue'
import type { AdminTheater, ImageFocus } from '~/types/api'
import {
  type AdminCinemaChange,
  isInFlight,
} from '~/composables/useAdminCinemaChanges'
import {
  CINEMA_HEADER,
  DEFAULT_CINEMA_FOCUS,
  sameFocus,
} from '~/utils/adminCinemaFraming'
import { cinemaCount, isSmallCinemaPhoto } from '~/utils/adminCinemaFilters'
import { adminCinemaPhotoURL } from '~/utils/adminCinemaImages'
import { cinemaLocation } from '~/utils/cinemaLocation'
import AdminCinemaDropzone from './AdminCinemaDropzone.vue'

/** One cinema: its photo or the one to send, its framing and both headers. */
const props = defineProps<{
  cinema: AdminTheater
  change: AdminCinemaChange | undefined
  importsEnabled: boolean
  /** Whether the photo comes from a batch, where files change cinema. */
  batch: boolean
  narrow: boolean
  position: number
  count: number
}>()
const emit = defineEmits<{
  step: [delta: -1 | 1]
  back: []
  file: [file: File]
  link: [url: string]
  focus: [focus: ImageFocus | null]
  cancel: []
  remove: []
  save: [next: boolean]
  detach: []
  refresh: []
}>()

const config = useRuntimeConfig()
const { origin } = window.location
const dropzone =
  useTemplateRef<InstanceType<typeof AdminCinemaDropzone>>('dropzone')
const replacing = ref(false)
const broken = ref(false)
const attempt = ref(0)
const phoneRatio = ref(CINEMA_HEADER.narrow.width / CINEMA_HEADER.narrow.height)

const busy = computed(() => !!props.change && isInFlight(props.change))
const candidate = computed(() => props.change?.photo ?? null)
const link = computed({
  get: () => (props.change?.kind === 'link' ? props.change.source : ''),
  set: (url) => emit('link', url),
})
const photo = computed(() => {
  if (candidate.value) return candidate.value
  const { image } = props.cinema
  return image
    ? {
        url: adminCinemaPhotoURL(
          config.public.apiBase,
          props.cinema,
          origin,
          1600,
        ),
        width: image.width,
        height: image.height,
      }
    : null
})
const dropping = computed(
  () => !photo.value || replacing.value || props.change?.kind === 'link',
)
const focus = computed(() =>
  props.change?.kind === 'photo' || props.change?.kind === 'focus'
    ? props.change.focus
    : (props.cinema.image?.focus ?? null),
)
const details = computed(() => {
  const { address, locality } = cinemaLocation(props.cinema)
  return [
    [address, locality].filter(Boolean).join(', '),
    cinemaCount(props.cinema.upcoming_showtimes, 'séance'),
  ]
    .filter(Boolean)
    .join(' · ')
})
const links = computed(() => {
  const search = encodeURIComponent(
    [
      /cin[ée]/i.test(props.cinema.name) ? '' : 'cinéma',
      props.cinema.name,
      props.cinema.city,
    ]
      .filter(Boolean)
      .join(' '),
  )
  const place = encodeURIComponent(
    [props.cinema.name, props.cinema.address, props.cinema.city]
      .filter(Boolean)
      .join(' '),
  )
  return [
    {
      label: 'Google Images',
      href: `https://www.google.com/search?udm=2&q=${search}`,
    },
    {
      label: 'Maps',
      href: `https://www.google.com/maps/search/?api=1&query=${place}`,
    },
    {
      label: 'Page',
      href: `/cinema/${encodeURIComponent(props.cinema.slug)}`,
    },
  ]
})
const progress = computed(() => {
  const { change } = props
  if (!change || !busy.value) return ''
  if (change.state === 'waiting') return 'En attente'
  if (change.kind === 'remove') return 'Suppression…'
  if (change.kind === 'focus') return 'Enregistrement…'
  if (change.kind === 'link') return 'Import…'
  return change.progress === null || change.progress >= 100
    ? 'Traitement…'
    : `Envoi ${change.progress} %`
})

function setFocus(next: ImageFocus) {
  emit('focus', sameFocus(next, DEFAULT_CINEMA_FOCUS) ? null : next)
}

async function replace() {
  replacing.value = true
  await nextTick()
  dropzone.value?.focus()
}

function cancel() {
  if (replacing.value) replacing.value = false
  else emit('cancel')
}

function retryPhoto() {
  broken.value = false
  attempt.value++
  emit('refresh')
}

watch(
  () => [props.cinema.theater_id, photo.value?.url],
  () => {
    replacing.value = false
    broken.value = false
  },
)
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col bg-surface max-lg:h-full lg:border-2 lg:border-ink lg:shadow-[5px_5px_0_#27272a]"
    :aria-label="cinema.name"
  >
    <AdminCinemaPanelHeader
      :title="cinema.name"
      :subtitle="details"
      :narrow="narrow"
      :position="position"
      :count="count"
      @step="emit('step', $event)"
      @back="emit('back')"
    >
      <template v-if="!narrow">
        <a
          v-for="item in links"
          :key="item.label"
          :href="item.href"
          target="_blank"
          rel="noopener noreferrer"
          class="editorial-button-outline min-h-10 shrink-0 px-3 py-1 whitespace-nowrap"
        >
          {{ item.label }}
          <ExternalLink :size="13" aria-hidden="true" />
          <span class="sr-only">(nouvel onglet)</span>
        </a>
      </template>
    </AdminCinemaPanelHeader>

    <div
      class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto overscroll-contain p-4 max-lg:py-3 lg:px-4 lg:py-3"
    >
      <template v-if="dropping">
        <AdminCinemaDropzone
          ref="dropzone"
          v-model:link="link"
          :imports-enabled="importsEnabled"
          :disabled="busy"
          :narrow="narrow"
          @file="emit('file', $event)"
          @import="emit('save', false)"
        />
        <nav
          v-if="narrow"
          class="grid grid-cols-3 gap-2"
          aria-label="Chercher une photo"
        >
          <a
            v-for="item in links"
            :key="item.label"
            :href="item.href"
            target="_blank"
            rel="noopener noreferrer"
            class="editorial-button-outline px-1"
            >{{
              item.label
            }}</a
          >
        </nav>
      </template>
      <template v-else-if="photo">
        <div
          class="grid gap-4 lg:flex-1 lg:grid-cols-[minmax(0,1fr)_240px] xl:grid-cols-[minmax(0,1fr)_318px] min-[100rem]:grid-cols-[minmax(0,1fr)_440px] min-[100rem]:gap-[18px]"
        >
          <div class="flex min-w-0 flex-col lg:min-h-[268px]">
            <div
              class="mb-1.5 flex min-h-[18px] flex-wrap items-center gap-x-3.5 text-xs font-bold"
            >
              <span>Photo</span>
              <span class="text-muted"
                >{{ cinemaCount(photo.width) }}
                × {{ cinemaCount(photo.height) }} px</span
              >
              <AdminCinemaMark v-if="isSmallCinemaPhoto(photo.width)"
                >Trop petite<span class="max-sm:hidden"
                  >, 1 800 px conseillés</span
                ></AdminCinemaMark
              >
              <button
                type="button"
                class="ml-auto cursor-pointer disabled:invisible font-mono text-[11px] text-accent underline underline-offset-2 hover:text-ink"
                :disabled="!focus || busy"
                @click="emit('focus', null)"
              >
                Cadrage par défaut
              </button>
            </div>
            <div
              v-if="broken"
              class="flex min-h-40 flex-1 flex-col items-center justify-center gap-3 border-2 border-ink bg-[#e8e6df] p-4 text-sm"
              role="alert"
            >
              Photo indisponible
              <button
                type="button"
                class="editorial-button-outline"
                @click="retryPhoto"
              >
                Réessayer
              </button>
            </div>
            <AdminCinemaStage
              v-else
              :key="`${photo.url}#${attempt}`"
              :src="photo.url"
              :width="photo.width"
              :height="photo.height"
              :focus="focus"
              :phone-ratio="phoneRatio"
              :narrow="narrow"
              :disabled="busy"
              @focus="setFocus"
              @error="broken = true"
            />
          </div>
          <AdminCinemaPreview
            :key="`narrow:${attempt}`"
            :cinema="cinema"
            :src="photo.url"
            :focus="focus"
            size="narrow"
            @ratio="phoneRatio = $event"
          />
        </div>
        <AdminCinemaPreview
          :key="`wide:${attempt}`"
          class="shrink-0"
          :cinema="cinema"
          :src="photo.url"
          :focus="focus"
          size="wide"
        />
      </template>
    </div>

    <p
      v-if="change?.error"
      class="border-t-2 border-primary bg-primary-soft px-4 py-2 text-sm text-primary"
      role="alert"
    >
      {{ change.error }}
    </p>

    <div
      v-if="photo || change"
      class="flex shrink-0 items-center gap-2.5 border-t-2 lg:flex-wrap border-ink px-4 py-2 lg:px-3.5"
    >
      <button
        v-if="batch && change?.kind === 'photo'"
        type="button"
        class="editorial-button-outline"
        :disabled="busy"
        @click="emit('detach')"
      >
        Changer de cinéma
      </button>
      <button
        v-else-if="!dropping"
        type="button"
        class="editorial-button-outline"
        :disabled="busy"
        @click="replace"
      >
        Remplacer
      </button>
      <button
        v-if="change || replacing"
        type="button"
        class="editorial-button-outline"
        :disabled="busy"
        @click="cancel"
      >
        {{ batch && change?.kind === 'photo' ? 'Retirer du lot' : 'Annuler' }}
      </button>
      <button
        v-else-if="cinema.image"
        type="button"
        class="editorial-button-danger"
        @click="emit('remove')"
      >
        Supprimer
      </button>

      <p
        class="ml-auto font-mono text-xs font-bold whitespace-nowrap tabular-nums"
        role="status"
      >
        {{ progress }}
      </p>
      <template v-if="!dropping || change?.kind === 'link'">
        <button
          type="button"
          :class="narrow ? 'editorial-button flex-1' : 'editorial-button-outline'"
          :disabled="!change || busy"
          @click="emit('save', false)"
        >
          {{ change?.state === 'failed' ? 'Réessayer' : 'Enregistrer' }}
        </button>
        <button
          v-if="!narrow"
          type="button"
          class="editorial-button"
          :disabled="!change || busy"
          aria-keyshortcuts="Control+Enter"
          @click="emit('save', true)"
        >
          Enregistrer et suivant
          <span class="contents max-xl:hidden"
            ><AdminTmdbKey label="Ctrl ↵" /></span
          >
        </button>
      </template>
    </div>
  </section>
</template>
