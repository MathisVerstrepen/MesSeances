<script setup lang="ts">
import { Bell, Check } from '@lucide/vue'
import type { AccountNotification } from '~/types/notifications'
import { unreadBadge } from '~/utils/notifications'

const PANEL_ITEMS = 6
// `nav`: full-height desktop navigation item; `compact`: mobile top-row icon.
const props = withDefaults(defineProps<{ variant?: 'nav' | 'compact' }>(), {
  variant: 'compact',
})
const panelId = computed(() => `notification-panel-${props.variant}`)
const center = useNotificationCenter()
const route = useRoute()
const open = ref(false)
const now = ref(new Date())
const root = useTemplateRef('root')
const trigger = useTemplateRef('trigger')
const badge = computed(() => unreadBadge(center.unreadCount.value))
// The panel opens on unread notifications when there are some.
const mode = ref<'unread' | 'all'>('all')
const unreadItems = computed(() =>
  center.items.value.filter((item) => !item.read),
)
const visible = computed(() =>
  (mode.value === 'unread' ? unreadItems.value : center.items.value).slice(
    0,
    PANEL_ITEMS,
  ),
)
const hasUnread = computed(
  () => center.unreadCount.value > 0 || unreadItems.value.length > 0,
)
const label = computed(() =>
  center.unreadCount.value
    ? `Notifications, ${center.unreadCount.value} non ${center.unreadCount.value === 1 ? 'lue' : 'lues'}`
    : 'Notifications',
)

function close(restoreFocus = false) {
  if (!open.value) return
  open.value = false
  if (restoreFocus) trigger.value?.focus({ preventScroll: true })
}
function toggle() {
  if (open.value) return close()
  now.value = new Date()
  mode.value = hasUnread.value ? 'unread' : 'all'
  open.value = true
  void center.load()
}
function select(item: AccountNotification) {
  void center.markRead(item)
  close()
}
function outside(event: PointerEvent) {
  const target = event.target
  if (open.value && !(target instanceof Node && root.value?.contains(target)))
    close()
}
function escape(event: KeyboardEvent) {
  if (open.value && event.key === 'Escape') close(true)
}

watch(
  () => route.fullPath,
  () => close(),
)
watch(center.owner, (owner) => {
  if (!owner) close()
})
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('keydown', escape)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('keydown', escape)
})
</script>

<template>
  <div v-if="center.owner.value" ref="root" class="relative">
    <button
      ref="trigger"
      type="button"
      class="flex items-center justify-center text-ink transition-colors hover:bg-highlight aria-expanded:bg-highlight"
      :class="variant === 'nav' ? 'nav-link h-full min-h-[4.5rem] w-14' : 'size-11'"
      :aria-label="label"
      :aria-controls="panelId"
      :aria-expanded="open"
      @click="toggle"
    >
      <span class="relative inline-flex">
        <Bell
          :size="variant === 'nav' ? 18 : 19"
          stroke-width="2.5"
          aria-hidden="true"
        />
        <span
          v-if="badge"
          data-notification-badge
          class="absolute -top-2 left-2.5 min-w-[1.125rem] rounded-full border-2 border-[#f8f7f2] bg-primary px-1 text-center font-mono text-[0.6rem] leading-[0.875rem] font-bold text-white"
          aria-hidden="true"
          >{{
            badge
          }}</span
        >
      </span>
    </button>
    <section
      v-if="open"
      :id="panelId"
      aria-label="Notifications récentes"
      class="absolute top-full right-0 z-40 flex max-h-[min(32rem,calc(100dvh-6rem))] w-[min(24rem,calc(100vw-2rem))] flex-col border-2 border-ink bg-surface text-ink shadow-[6px_6px_0_#27272a]"
      :class="variant === 'nav' ? 'mt-0.5' : 'mt-2'"
    >
      <header class="shrink-0 border-b-2 border-ink px-4 py-3">
        <div class="flex items-center justify-between gap-3">
          <h2
            class="flex min-w-0 items-baseline gap-2 [font-family:'Noto_Sans_Variable',sans-serif] text-lg font-black tracking-[-0.035em]"
          >
            Notifications
            <span
              v-if="center.unreadCount.value"
              class="font-sans text-xs font-semibold tracking-normal text-muted"
              >{{ center.unreadCount.value }}
              non
              {{ center.unreadCount.value === 1 ? 'lue' : 'lues' }}</span
            >
          </h2>
          <button
            v-if="hasUnread"
            type="button"
            class="-my-3 min-h-11 shrink-0 font-mono text-[0.68rem] font-bold uppercase underline decoration-2 underline-offset-4 hover:text-primary disabled:cursor-not-allowed disabled:opacity-50"
            :disabled="center.pendingRead.value"
            @click="center.markAllRead()"
          >
            Tout lire
          </button>
        </div>
        <div
          v-if="center.items.value.length"
          role="group"
          aria-label="Notifications affichées"
          class="mt-3 grid grid-cols-2 border-2 border-ink"
        >
          <button
            type="button"
            class="min-h-9 text-xs font-bold hover:bg-highlight/40 aria-pressed:bg-ink aria-pressed:text-white"
            :aria-pressed="mode === 'unread'"
            @click="mode = 'unread'"
          >
            Non lues
          </button>
          <button
            type="button"
            class="min-h-9 border-l-2 border-ink text-xs font-bold hover:bg-highlight/40 aria-pressed:bg-ink aria-pressed:text-white"
            :aria-pressed="mode === 'all'"
            @click="mode = 'all'"
          >
            Toutes
          </button>
        </div>
      </header>
      <div
        class="min-h-0 flex-1 overflow-y-auto overscroll-contain"
        :aria-busy="center.loading.value"
      >
        <SkeletonStatus
          v-if="center.loading.value && !center.items.value.length"
          label="Chargement des notifications…"
          :delay="0"
        >
          <NotificationListSkeleton compact />
        </SkeletonStatus>
        <div v-else-if="center.error.value" class="space-y-3 p-4">
          <p role="alert" class="editorial-alert p-3">
            {{ center.error.value }}
          </p>
          <button
            type="button"
            class="editorial-button-outline"
            @click="center.load(true)"
          >
            Réessayer
          </button>
        </div>
        <div v-else-if="!center.items.value.length" class="space-y-2 p-4">
          <p class="text-sm font-semibold">
            Aucune notification pour l’instant.
          </p>
          <p class="text-sm text-muted">
            Créez une alerte pour être prévenu des nouveautés dans vos cinémas
            ou de la programmation des films de votre watchlist.
          </p>
        </div>
        <div
          v-else-if="mode === 'unread' && !unreadItems.length"
          class="px-4 py-7 text-center"
        >
          <span
            class="mx-auto mb-2 grid size-11 place-items-center border-2 border-ink bg-highlight"
            aria-hidden="true"
            ><Check :size="20" /></span
          >
          <p class="font-bold">Vous êtes à jour</p>
          <p class="mt-1 text-sm text-muted">
            Les nouvelles notifications arriveront ici.
          </p>
          <button
            type="button"
            class="mt-2 min-h-11 font-mono text-[0.68rem] font-bold uppercase underline decoration-2 underline-offset-4 hover:text-primary"
            @click="mode = 'all'"
          >
            Voir les précédentes
          </button>
        </div>
        <ul v-else class="divide-y divide-ink/10">
          <li v-for="item in visible" :key="item.id">
            <NotificationListItem
              :item="item"
              :now="now"
              compact
              @open="select"
            />
          </li>
        </ul>
        <p
          v-if="center.actionError.value"
          role="alert"
          class="editorial-alert m-4 p-3"
        >
          {{ center.actionError.value }}
        </p>
      </div>
      <footer class="grid shrink-0 grid-cols-2 border-t-2 border-ink">
        <NuxtLink
          to="/compte/notifications"
          :prefetch="false"
          class="flex min-h-12 items-center justify-center border-r-2 border-ink px-3 font-mono text-[0.68rem] font-bold uppercase hover:bg-highlight"
          >Tout voir</NuxtLink
        >
        <NuxtLink
          to="/compte/notifications?onglet=alertes"
          :prefetch="false"
          class="flex min-h-12 items-center justify-center px-3 font-mono text-[0.68rem] font-bold uppercase hover:bg-highlight"
          >Gérer les alertes</NuxtLink
        >
      </footer>
    </section>
  </div>
</template>
