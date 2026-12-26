<script setup lang="ts">
import { AlertTriangle, LoaderCircle, LogOut, RefreshCw } from '@lucide/vue'
import AdminHomeRow from '~/components/admin/AdminHomeRow.vue'
import AdminMenu from '~/components/admin/AdminMenu.vue'
import { formatPastRun } from '~/utils/adminSyncScheduleTime'
import {
  ADMIN_TOOL_GROUPS,
  ADMIN_TOOLS,
  adminToolOfDigit,
} from '~/utils/adminTools'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Administration - MesSeances' })

const REFRESH_DELAY = 60_000

const { summary, rows, readAt, loading, error, load } = useAdminSummary()
const { loggingOut, logoutError, logout } = useAdminLogout()
const menu = useTemplateRef<{ show: () => void }>('menu')

const some = useMinWidth(1024)
const most = useMinWidth(1280)
const all = useMinWidth(1600)
const columns = computed(() => {
  if (all.value) return 5
  if (most.value) return 4
  return some.value ? 2 : 0
})

const groups = ADMIN_TOOL_GROUPS.map((name) => ({
  name,
  tools: ADMIN_TOOLS.filter((tool) => tool.group === name),
}))
const row = (index: number) => rows.value?.[index] ?? null
const time = computed(() =>
  summary.value
    ? formatPastRun(Date.parse(summary.value.generated_at), readAt.value)
    : '',
)

function onKeydown(event: KeyboardEvent) {
  if (
    event.defaultPrevented ||
    event.repeat ||
    event.ctrlKey ||
    event.metaKey ||
    event.altKey ||
    document.querySelector('dialog[open]') ||
    (event.target instanceof Element &&
      event.target.closest('input, textarea, select, [contenteditable]'))
  )
    return
  const tool = adminToolOfDigit(event.key)
  if (tool) void navigateTo(tool.path)
  else if (event.key === '/') menu.value?.show()
  else return
  event.preventDefault()
}

let timer: ReturnType<typeof setInterval> | undefined
function refreshWhenVisible() {
  if (document.visibilityState === 'visible' && !loggingOut.value) void load()
}

onMounted(() => {
  refreshWhenVisible()
  timer = setInterval(refreshWhenVisible, REFRESH_DELAY)
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('visibilitychange', refreshWhenVisible)
})
onBeforeUnmount(() => {
  clearInterval(timer)
  logoutError.value = ''
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('visibilitychange', refreshWhenVisible)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-3 pb-6 lg:min-h-[calc(100dvh-74px)] lg:px-6 lg:pt-2 lg:pb-4"
  >
    <header
      class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2.5 lg:h-[52px]"
    >
      <h1 class="editorial-title text-[28px]">Administration</h1>
      <AdminMenu
        ref="menu"
        variant="field"
        class="max-lg:order-1 max-lg:w-full lg:w-80 min-[100rem]:w-[400px]"
      />
      <div class="ml-auto flex gap-3">
        <button
          type="button"
          class="editorial-button-outline min-w-[86px] px-3 py-0 max-sm:hidden lg:min-h-10"
          aria-label="Actualiser"
          :disabled="loading"
          @click="load(true)"
        >
          <RefreshCw
            :size="16"
            :class="loading ? 'motion-safe:animate-spin' : ''"
            aria-hidden="true"
          />
          <span class="tabular-nums">{{ time }}</span>
        </button>
        <button
          type="button"
          class="editorial-button-outline px-3 py-0 max-sm:w-11 lg:min-h-10"
          :disabled="loggingOut"
          @click="logout"
        >
          <LoaderCircle
            v-if="loggingOut"
            :size="16"
            class="shrink-0 motion-safe:animate-spin"
            aria-hidden="true"
          />
          <LogOut v-else :size="16" class="shrink-0" aria-hidden="true" />
          <span class="max-sm:sr-only">{{
            loggingOut ? 'Déconnexion…' : 'Se déconnecter'
          }}</span>
        </button>
      </div>
    </header>

    <div
      v-if="logoutError || (error && summary)"
      class="editorial-alert mt-2 flex shrink-0 flex-wrap items-center gap-x-3 px-3 py-1 lg:mt-0 lg:mb-2"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p class="py-1.5">
        {{ logoutError || `Nombres de ${time} : ${error}` }}
      </p>
      <button
        v-if="!logoutError"
        type="button"
        class="min-h-11 font-semibold underline underline-offset-2 disabled:opacity-50 lg:min-h-8"
        :disabled="loading"
        @click="load()"
      >
        Réessayer
      </button>
    </div>

    <div
      class="flex flex-1 flex-col border-2 border-ink bg-surface max-lg:mt-3"
      :aria-busy="loading && !summary"
    >
      <section
        v-for="group in groups"
        :key="group.name"
        class="contents"
        :aria-label="group.name"
      >
        <h2
          class="flex h-[30px] shrink-0 items-center border-b-2 border-ink bg-highlight px-3 font-mono text-xs font-bold lg:h-[25px] lg:px-3.5 min-[100rem]:h-[27px]"
          :class="group.name === 'Séances' ? '' : 'border-t-2'"
        >
          {{ group.name }}
        </h2>
        <AdminHomeRow
          v-for="tool in group.tools"
          :key="tool.key"
          :tool="tool"
          :digit="ADMIN_TOOLS.indexOf(tool) + 1"
          :row="row(ADMIN_TOOLS.indexOf(tool))"
          :failed="error !== ''"
          :retrying="loading"
          :columns="columns"
          @retry="load()"
        />
      </section>
    </div>
  </main>
</template>
