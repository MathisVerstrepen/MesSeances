<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import {
  getApiErrorStatus,
  getFrenchAdminApiError,
} from '~/composables/useMesSeancesApi'
import {
  findAdminMovie,
  useAdminMovieDrafts,
} from '~/composables/useAdminMovieDrafts'
import AdminMoviesWorkspace from '~/components/admin/AdminMoviesWorkspace.vue'

definePageMeta({ middleware: 'admin-auth' })

useHead({ title: 'Métadonnées des films - MesSeances' })

const LEAVE_MESSAGE =
  'Quitter la page ? Les modifications non enregistrées seront perdues.'

const api = useMesSeancesApi()
const drafts = useAdminMovieDrafts({
  update: api.adminUpdateMovie,
  find: (item) => findAdminMovie(api.adminMovies, item),
  isConflict: (error) => getApiErrorStatus(error) === 409,
  errorMessage: getFrenchAdminApiError,
})
const { dirtyIds } = drafts
const workspace = ref<InstanceType<typeof AdminMoviesWorkspace> | null>(null)
const notice = ref('')

async function saveAll() {
  if (!dirtyIds.value.length) return
  const { saved, failed } = await drafts.saveAll()
  notice.value = failed.length
    ? ''
    : `${saved} film${saved > 1 ? 's' : ''} enregistré${saved > 1 ? 's' : ''}`
  workspace.value?.onSaved(failed)
}

function cancelAll() {
  const count = dirtyIds.value.length
  const question =
    count > 1
      ? `Annuler les modifications de ${count} films ?`
      : 'Annuler les modifications de ce film ?'
  if (window.confirm(question)) drafts.cancelAll()
}

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (dirtyIds.value.length) event.preventDefault()
}

watch(
  () => dirtyIds.value.length,
  (count) => {
    if (count) notice.value = ''
  },
)
onBeforeRouteLeave(
  () => !dirtyIds.value.length || window.confirm(LEAVE_MESSAGE),
)
onMounted(() => window.addEventListener('beforeunload', warnBeforeUnload))
onBeforeUnmount(() =>
  window.removeEventListener('beforeunload', warnBeforeUnload),
)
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
        class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold text-ink underline underline-offset-4 hover:text-primary max-lg:w-full"
      >
        <ArrowLeft :size="16" aria-hidden="true" />
        Administration
      </NuxtLink>
      <h1 class="editorial-title text-[28px]">Métadonnées des films</h1>
      <AdminMoviesPendingBar
        class="lg:ml-auto"
        :drafts="drafts"
        :notice="notice"
        @save="saveAll"
        @cancel="cancelAll"
      />
    </div>

    <ClientOnly>
      <AdminMoviesWorkspace
        ref="workspace"
        :drafts="drafts"
        @save-all="saveAll"
      />
      <template #fallback>
        <EditorialStatePanel semantic="status" live="polite" size="compact">
          <AdminSkeletonRows label="Chargement de l’éditeur…" :rows="6" />
        </EditorialStatePanel>
      </template>
    </ClientOnly>
  </main>
</template>
