<script setup lang="ts">
import { AlertTriangle, CircleCheck, Clock, RefreshCw } from '@lucide/vue'
import type {
  AdminDataQualityAlert,
  AdminDataQualityResponse,
  AdminDataQualitySeverity,
} from '~/types/api'
import {
  adminDataQualitySeverityLabels,
  adminDataQualityView,
  adminDataQualityViews,
  countAdminDataQuality,
  groupAdminDataQualityAlerts,
  type AdminDataQualityView,
} from '~/utils/adminDataQuality'
import { countLabel, formatCount } from '~/utils/adminTmdbReview'
import { momentPhrase, parisDate } from '~/utils/adminUpcomingView'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Qualité des données - Administration - MesSeances' })

const REFRESH_DELAY = 60_000

const api = useMesSeancesApi()
const route = useRoute()
const overview = shallowRef<AdminDataQualityResponse | null>(null)
const loading = ref(false)
const error = ref('')
const notice = ref('')
const now = ref(0)
const dismissing = ref<AdminDataQualityAlert | null>(null)
const restoring = ref('')
const saving = ref(false)
const saveError = ref('')

const view = computed(() => adminDataQualityView(route.query.etat))
const views = computed(() =>
  adminDataQualityViews.map((item) => ({
    ...item,
    count: overview.value
      ? countAdminDataQuality(overview.value, item.value)
      : 0,
  })),
)
const groups = computed(() =>
  overview.value ? groupAdminDataQualityAlerts(overview.value, view.value) : [],
)
const evaluated = computed(() =>
  overview.value?.evaluated_at
    ? momentPhrase(overview.value.evaluated_at, new Date(now.value))
    : '',
)
const title = (key: string) =>
  overview.value?.checks.find((check) => check.key === key)?.title

const severityClasses = {
  important: 'bg-primary text-white',
  to_check: 'bg-amber-200',
  info: 'bg-surface',
} satisfies Record<AdminDataQualitySeverity, string>

function show(value: AdminDataQualityView) {
  void navigateTo(
    { query: value === 'toutes' ? {} : { etat: value } },
    { replace: true },
  )
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    overview.value = await api.adminDataQuality()
    now.value = Date.now()
    error.value = ''
  } catch (cause) {
    error.value = getFrenchAdminApiError(cause)
  } finally {
    loading.value = false
  }
}

/** Reads the list again after a change, also one refused as out of date. */
async function change(request: Promise<unknown>, done: string) {
  notice.value = ''
  let failure = ''
  try {
    await request
    notice.value = done
  } catch (cause) {
    failure = getFrenchAdminApiError(cause)
  }
  await load()
  return failure
}

function ask(alert: AdminDataQualityAlert) {
  saveError.value = ''
  dismissing.value = alert
}

async function dismiss(reason: string, until: string | null) {
  const alert = dismissing.value
  if (!alert || saving.value) return
  saving.value = true
  saveError.value = await change(
    api.adminDismissDataQualityAlert(alert.id, reason, until),
    `${alert.name} : alerte écartée`,
  )
  saving.value = false
  if (!saveError.value) dismissing.value = null
}

async function restore(alert: AdminDataQualityAlert) {
  if (restoring.value) return
  restoring.value = alert.id
  const failure = await change(
    api.adminRestoreDataQualityAlert(alert.id),
    `${alert.name} : alerte rétablie`,
  )
  restoring.value = ''
  if (failure) error.value = failure
}

function refreshWhenVisible() {
  if (document.visibilityState === 'visible' && !saving.value) void load()
}

let timer: ReturnType<typeof setInterval> | undefined
onMounted(async () => {
  timer = setInterval(refreshWhenVisible, REFRESH_DELAY)
  document.addEventListener('visibilitychange', refreshWhenVisible)
  await load()
  await nextTick()
  // The alert opened from the home page.
  document
    .getElementById(`alerte-${String(route.query.alerte ?? '')}`)
    ?.scrollIntoView({ block: 'center' })
})
onBeforeUnmount(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', refreshWhenVisible)
})
</script>

<template>
  <main class="flex flex-col px-4 pt-2.5 pb-6 lg:px-6">
    <header class="flex flex-wrap items-center gap-x-4 gap-y-1 lg:min-h-11">
      <AdminMenu />
      <h1
        class="editorial-heading text-2xl leading-[1.05] tracking-[-0.05em] max-sm:order-1 max-sm:w-full lg:text-[28px]"
      >
        Qualité des données
      </h1>
      <p v-if="evaluated" class="font-mono text-xs max-sm:order-2">
        Évaluée {{ evaluated }}
        <template v-if="overview?.undetermined"
          >· {{ countLabel(overview.undetermined, 'cinéma') }} en attente du
          programme de mercredi</template
        >
      </p>
      <p
        class="font-mono text-xs font-bold text-accent empty:hidden max-sm:order-3 max-sm:w-full"
        role="status"
      >
        {{ notice }}
      </p>
      <button
        type="button"
        class="editorial-button-outline ml-auto px-3 py-0 lg:min-h-10"
        :disabled="loading"
        @click="load"
      >
        <RefreshCw
          :size="16"
          :class="loading ? 'motion-safe:animate-spin' : ''"
          aria-hidden="true"
        />
        Actualiser
      </button>
    </header>

    <div
      v-if="error"
      class="editorial-alert mt-2 flex flex-wrap items-center gap-x-3 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p class="py-1.5">{{ error }}</p>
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
      <AdminSkeletonRows label="Chargement des alertes…" :rows="5" />
    </EditorialStatePanel>

    <template v-else-if="overview">
      <div
        class="-mr-4 mt-3 flex overflow-x-auto p-0.5 [scrollbar-width:none] sm:mr-0 lg:-mx-0.5"
        role="group"
        aria-label="Alertes affichées"
      >
        <button
          v-for="item in views"
          :key="item.value"
          type="button"
          class="flex h-11 shrink-0 items-center gap-1.5 border-2 border-ink px-2.5 font-mono text-xs font-bold whitespace-nowrap not-first:-ml-0.5 hover:bg-highlight/50 focus-visible:z-1 lg:h-9"
          :class="view === item.value ? 'bg-highlight' : 'bg-surface'"
          :aria-pressed="view === item.value"
          @click="show(item.value)"
        >
          {{ item.label }}
          <span class="font-normal tabular-nums">{{
            formatCount(item.count)
          }}</span>
        </button>
      </div>

      <ul
        v-if="view === 'ecartees' && overview.dismissed.length"
        class="mt-3 border-2 border-ink bg-surface"
        aria-label="Alertes écartées"
      >
        <AdminDataQualityRow
          v-for="alert in overview.dismissed"
          :key="alert.id"
          :alert="alert"
          :check="title(alert.check)"
          :current="route.query.alerte === alert.id"
          :now="now"
        >
          <button
            type="button"
            class="editorial-button-outline px-3 py-0 lg:min-h-9"
            :disabled="restoring !== ''"
            @click="restore(alert)"
          >
            Rétablir<span class="sr-only"> l’alerte de {{ alert.name }}</span>
          </button>
        </AdminDataQualityRow>
      </ul>

      <section
        v-for="group in groups"
        :key="group.check.key"
        class="mt-4 border-2 border-ink bg-surface"
        :aria-labelledby="`controle-${group.check.key}`"
      >
        <div
          class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b-2 border-ink bg-highlight px-3 py-2 lg:px-3.5"
        >
          <h2
            :id="`controle-${group.check.key}`"
            class="editorial-heading text-[17px]"
          >
            {{ group.check.title }}
          </h2>
          <span
            class="border-2 border-ink px-1.5 font-mono text-xs leading-5 font-bold"
            :class="severityClasses[group.check.severity]"
            >{{
              adminDataQualitySeverityLabels[group.check.severity]
            }}</span
          >
          <span class="ml-auto font-mono text-sm font-bold tabular-nums">{{
            formatCount(group.alerts.length)
          }}</span>
        </div>
        <ul>
          <AdminDataQualityRow
            v-for="alert in group.alerts"
            :key="alert.id"
            :alert="alert"
            :current="route.query.alerte === alert.id"
            :now="now"
          >
            <button
              type="button"
              class="editorial-button-outline px-3 py-0 lg:min-h-9"
              @click="ask(alert)"
            >
              C’est normal<span class="sr-only"> pour {{ alert.name }}</span>
            </button>
          </AdminDataQualityRow>
        </ul>
      </section>

      <EditorialStatePanel
        v-if="!views.find(({ value }) => value === view)?.count"
        class="mt-4"
        size="compact"
        shadow="small"
      >
        <template #icon>
          <component
            :is="overview.evaluated_at ? CircleCheck : Clock"
            :size="28"
            aria-hidden="true"
          />
        </template>
        <h2 class="editorial-heading">
          {{
            view === 'ecartees'
              ? 'Aucune alerte écartée'
              : overview.evaluated_at
                ? 'Aucune alerte'
                : 'Première évaluation à venir'
          }}
        </h2>
      </EditorialStatePanel>
    </template>

    <AdminDataQualityDialog
      v-if="dismissing"
      :alert="dismissing"
      :today="parisDate(new Date(now))"
      :busy="saving"
      :error="saveError"
      @cancel="dismissing = null"
      @confirm="dismiss"
    />
  </main>
</template>
