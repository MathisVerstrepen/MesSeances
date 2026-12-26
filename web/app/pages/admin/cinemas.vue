<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import type { AdminTheater } from '~/types/api'
import {
  type AdminCinemaChange,
  useAdminCinemaChanges,
} from '~/composables/useAdminCinemaChanges'
import { useAdminCinemas } from '~/composables/useAdminCinemas'
import {
  getApiErrorCode,
  getApiErrorStatus,
} from '~/composables/useMesSeancesApi'
import {
  AdminCinemaImageError,
  cinemaImageErrorMessage,
  cinemaImageURLError,
} from '~/utils/adminCinemaImages'
import { releaseCinemaPhoto } from '~/utils/adminCinemaPhotos'
import AdminCinemasWorkspace from '~/components/admin/AdminCinemasWorkspace.vue'

definePageMeta({ middleware: 'admin-auth' })

useHead({ title: 'Images des cinémas - MesSeances' })

const LEAVE_MESSAGE =
  'Quitter la page ? Les photos et cadrages non envoyés seront perdus.'

const api = useMesSeancesApi()
const requests = import.meta.client ? new AbortController() : null
const batch = ref(false)
const workspace = ref<InstanceType<typeof AdminCinemasWorkspace> | null>(null)

// Uploads carry their code directly, other requests the usual envelope.
function errorCode(cause: unknown): string | undefined {
  return cause instanceof AdminCinemaImageError
    ? cause.code
    : getApiErrorCode(cause)
}

function errorMessage(cause: unknown): string {
  return cinemaImageErrorMessage(getApiErrorStatus(cause), errorCode(cause))
}

const inventory = useAdminCinemas({ load: api.adminTheaters, errorMessage })

async function sendChange(
  change: AdminCinemaChange,
  cinema: AdminTheater,
  onProgress: (percent: number | null) => void,
) {
  const signal = requests!.signal
  const key = [cinema.provider, cinema.provider_theater_id] as const
  const revision = { expected_revision: change.revision }
  if (change.kind === 'photo')
    return api.adminUploadTheaterImage(
      ...key,
      change.photo!.file,
      change.revision,
      signal,
      onProgress,
      change.focus,
    )
  if (change.kind === 'focus')
    return api.adminSetTheaterImageFocus(
      ...key,
      { ...revision, focus: change.focus },
      signal,
    )
  if (change.kind === 'remove')
    return api.adminRemoveTheaterImage(...key, revision, signal)
  if (cinemaImageURLError(change.source))
    throw new AdminCinemaImageError(400, 'invalid_image_url')
  return api.adminImportTheaterImage(
    ...key,
    { ...revision, url: change.source },
    signal,
  )
}

const store = useAdminCinemaChanges({
  find: (cinema) => inventory.byId.value.get(cinema),
  send: sendChange,
  apply: inventory.apply,
  refresh: inventory.load,
  errorCode,
  errorMessage,
  release: releaseCinemaPhoto,
  wait: (milliseconds) =>
    new Promise((resolve) => {
      setTimeout(resolve, milliseconds)
    }),
})
const { changes } = store

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (changes.value.length) event.preventDefault()
}

onBeforeRouteLeave(() => !changes.value.length || window.confirm(LEAVE_MESSAGE))
onMounted(() => window.addEventListener('beforeunload', warnBeforeUnload))
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', warnBeforeUnload)
  requests?.abort()
  inventory.dispose()
  store.dispose()
})
</script>

<template>
  <main
    class="flex flex-col px-4 pb-8 sm:px-6 lg:h-[calc(100dvh-74px)] lg:min-h-[640px] lg:pb-4"
  >
    <div
      class="flex min-h-[60px] flex-wrap items-center gap-x-5 gap-y-1 max-lg:py-3"
    >
      <NuxtLink
        to="/admin"
        class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold text-ink underline underline-offset-4 hover:text-primary max-lg:min-h-8 max-lg:w-full"
      >
        <ArrowLeft :size="16" aria-hidden="true" />
        Administration
      </NuxtLink>
      <h1 class="editorial-title text-[28px]">Images des cinémas</h1>
      <AdminCinemasPendingBar
        v-if="batch"
        :changes="store"
        @send="workspace?.sendAll()"
        @clear="workspace?.clearAll()"
      />
    </div>

    <ClientOnly>
      <AdminCinemasWorkspace
        ref="workspace"
        v-model:batch="batch"
        :inventory="inventory"
        :store="store"
      />
      <template #fallback>
        <EditorialStatePanel semantic="status" live="polite" size="compact">
          <AdminSkeletonRows label="Chargement des cinémas…" :rows="6" />
        </EditorialStatePanel>
      </template>
    </ClientOnly>
  </main>
</template>
