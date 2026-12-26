<script setup lang="ts">
import { AlertTriangle, ArrowLeft, RefreshCw } from '@lucide/vue'
import AdminSyncScheduleDrawer from '~/components/admin/AdminSyncScheduleDrawer.vue'
import type { AdminRatingsResponse, AdminRatingSource } from '~/types/api'
import {
  adminRatingSiteNames,
  adminRatingState,
  sortAdminRatingSites,
} from '~/utils/adminRatings'
import { formatPastRun } from '~/utils/adminSyncScheduleTime'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Notes des films - Administration - MesSeances' })

const REFRESH_DELAY = 30_000

const api = useMesSeancesApi()
const route = useRoute()
const overview = shallowRef<AdminRatingsResponse | null>(null)
const loading = ref(false)
const error = ref('')
/** The time of the answer: the page and the API agree on what is late. */
const now = ref(0)

const sites = computed(() =>
  sortAdminRatingSites(overview.value?.sources ?? []),
)
/** From 1280 px the site stays beside the list, else it covers the page. */
const beside = ref(true)
const asked = computed(
  () => sites.value.find(({ source }) => source === route.query.site) ?? null,
)
/** Beside the list, the site to look at first is open without asking. */
const opened = computed(() => {
  if (asked.value || !beside.value) return asked.value
  const tone = (wanted: string) =>
    sites.value.find(
      (site) => adminRatingState(site, now.value).tone === wanted,
    )
  return (
    tone('failed') ?? tone('attention') ?? tone('running') ?? sites.value[0]
  )
})
const time = computed(() =>
  overview.value ? formatPastRun(now.value, now.value) : '',
)

function show(source: AdminRatingSource | null) {
  void navigateTo({ query: source ? { site: source } : {} }, { replace: true })
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    overview.value = await api.adminRatings()
    now.value = Date.parse(overview.value.generated_at)
    error.value = ''
  } catch (cause) {
    error.value = getFrenchAdminApiError(cause)
  } finally {
    loading.value = false
  }
}
function refreshWhenVisible() {
  if (document.visibilityState === 'visible') void load()
}

let timer: ReturnType<typeof setInterval> | undefined
let wide: MediaQueryList | undefined
function readWidth() {
  beside.value = wide?.matches ?? true
}
onMounted(() => {
  wide = window.matchMedia('(min-width: 1280px)')
  wide.addEventListener('change', readWidth)
  readWidth()
  void load()
  timer = setInterval(refreshWhenVisible, REFRESH_DELAY)
  document.addEventListener('visibilitychange', refreshWhenVisible)
})
onBeforeUnmount(() => {
  clearInterval(timer)
  wide?.removeEventListener('change', readWidth)
  document.removeEventListener('visibilitychange', refreshWhenVisible)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2.5 pb-3 lg:h-[calc(100dvh-74px)] lg:min-h-[480px] lg:px-6"
  >
    <header
      class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 lg:min-h-11"
    >
      <AdminMenu />
      <h1
        class="editorial-heading text-2xl leading-[1.05] tracking-[-0.05em] max-sm:order-1 max-sm:w-full lg:text-[28px]"
      >
        Notes des films
      </h1>
      <button
        type="button"
        class="editorial-button-outline ml-auto min-w-[86px] px-3 py-0 lg:min-h-10"
        aria-label="Actualiser"
        :disabled="loading"
        @click="load"
      >
        <RefreshCw
          :size="16"
          :class="loading ? 'motion-safe:animate-spin' : ''"
          aria-hidden="true"
        />
        <span class="tabular-nums">{{ time }}</span>
      </button>
    </header>

    <div
      v-if="error"
      class="editorial-alert mt-2 flex shrink-0 flex-wrap items-center gap-x-3 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p class="py-1.5">
        {{ overview ? `État de ${time} : ${error}` : error }}
      </p>
      <button
        type="button"
        class="min-h-11 font-semibold underline underline-offset-2 disabled:opacity-50 lg:min-h-8"
        :disabled="loading"
        @click="load"
      >
        Réessayer
      </button>
    </div>

    <EditorialStatePanel
      v-if="!overview && !error"
      class="mt-3"
      semantic="status"
      live="polite"
      size="compact"
      shadow="small"
    >
      <AdminSkeletonRows label="Chargement de l’état des notes…" :rows="5" />
    </EditorialStatePanel>

    <div v-else-if="overview" class="mt-3 flex min-h-0 flex-1 gap-4">
      <AdminRatingTable
        :sites="sites"
        :films="overview.films"
        :open="opened?.source ?? null"
        :now="now"
        @open="show"
      />
      <component
        :is="beside ? 'aside' : AdminSyncScheduleDrawer"
        v-if="opened"
        :label="adminRatingSiteNames[opened.source]"
        :aria-label="adminRatingSiteNames[opened.source]"
        :class="{
          'w-[392px] shrink-0 overflow-y-auto border-2 border-ink bg-surface min-[1600px]:w-[460px]':
            beside,
        }"
        @close="show(null)"
      >
        <div
          class="sticky top-0 z-10 flex min-h-14 items-center gap-2 border-b-2 border-ink bg-highlight px-3.5 xl:min-h-[46px]"
        >
          <button
            v-if="!beside"
            type="button"
            class="-ml-3 grid size-11 shrink-0 place-items-center hover:text-primary"
            aria-label="Retour"
            @click="show(null)"
          >
            <ArrowLeft :size="18" aria-hidden="true" />
          </button>
          <h2 class="editorial-heading min-w-0 truncate text-[19px]">
            {{ adminRatingSiteNames[opened.source] }}
          </h2>
        </div>
        <AdminRatingPanel :site="opened" :films="overview.films" :now="now" />
      </component>
    </div>
  </main>
</template>
