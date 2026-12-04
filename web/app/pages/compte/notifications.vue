<script setup lang="ts">
import {
  Bell,
  BellPlus,
  ChevronRight,
  LoaderCircle,
  Mail,
  Plus,
  Smartphone,
} from '@lucide/vue'
import type {
  AccountNotification,
  DigestFrequency,
  NotificationRule,
  NotificationRuleDraft,
} from '~/types/notifications'
import {
  digestFrequencySummary,
  groupNotificationsByDate,
  isPlanningNotificationKind,
  notificationRuleSuggestions,
  notificationRuleTheaterCount,
  notificationRuleTitle,
  notificationScopeSummary,
  planningRuleDescription,
  unavailableNotificationKinds,
} from '~/utils/notifications'
import { singularQueryValue } from '~/utils/routeQuery'

definePageMeta({ middleware: 'account-auth' })
useHead({ title: 'Notifications - MesSeances' })

type Tab = 'inbox' | 'alerts'
type Dialog =
  | {
      type: 'rule'
      rule: NotificationRule | null
      preset: Partial<NotificationRuleDraft> | null
    }
  | { type: 'push' }
  | { type: 'email' }

const route = useRoute()
const account = useAccountSession()
const center = useNotificationCenter()
const rules = useNotificationRules()
const push = useWebPush()
const digest = useNotificationDigest()
const follows = useCinemaFollows()
const preferences = useCinemaPreferences()

// Account pages strip URL fragments; the tab lives in the query instead.
const tab = computed<Tab>(() =>
  route.query.onglet === 'alertes' ? 'alerts' : 'inbox',
)
const now = ref(new Date())
const dialog = ref<Dialog | null>(null)
const dialogError = ref('')
const listError = ref('')
const announcement = ref('')
const highlighted = ref<string | null>(null)
// Switch positions shown while their save is in flight.
const pendingToggles = ref<Record<string, boolean>>({})
let highlightTimer: ReturnType<typeof setTimeout> | undefined

const followedIds = computed(() => [...follows.ids.value])
const preferredIds = computed(() => preferences.favoriteTheaterIds.value)
const catalog = computed(() => preferences.theaters.value)
const theaterNames = computed(
  () => new Map(catalog.value.map((theater) => [theater.id, theater.name])),
)
const username = computed(() =>
  account.session.value?.state === 'complete'
    ? (account.session.value.account?.username ?? '')
    : '',
)
const digestFrequency = computed<DigestFrequency | null>(() =>
  digest.digest.value?.available ? digest.digest.value.frequency : null,
)
const emailAvailable = computed(() => digestFrequency.value !== null)
const followedDirectorIds = computed(() =>
  rules.rules.value.flatMap((rule) =>
    rule.kind === 'director_screening' && rule.director
      ? [rule.director.id]
      : [],
  ),
)
const reminderLeads = computed(
  () => rules.snapshot.value?.reminder_leads ?? [15, 30, 60, 120, 180, 1440],
)
const editedRuleId = computed(() =>
  dialog.value?.type === 'rule' ? (dialog.value.rule?.id ?? null) : null,
)
// Delays of the other planning reminders: each delay is used once.
const usedReminderLeads = computed(() =>
  rules.rules.value.flatMap((rule) =>
    rule.kind === 'planning_reminder' &&
    rule.lead_minutes &&
    rule.id !== editedRuleId.value
      ? [rule.lead_minutes]
      : [],
  ),
)
const unavailableKinds = computed(() =>
  unavailableNotificationKinds(rules.rules.value, {
    atLimit: rules.atLimit.value,
    directorAtLimit: rules.directorAtLimit.value,
    reminderLeads: reminderLeads.value,
  }),
)
const allKindsAtLimit = computed(
  () => rules.atLimit.value && rules.directorAtLimit.value,
)
const suggestions = computed(() =>
  notificationRuleSuggestions(rules.rules.value, {
    followedCount: followedIds.value.length,
    preferredCount: preferredIds.value.length,
    reminderLeads: reminderLeads.value,
    unavailable: unavailableKinds.value,
  }),
)
const groups = computed(() =>
  [
    {
      key: 'cinemas',
      label: 'À l’affiche',
      rules: rules.rules.value.filter(
        (rule) => !isPlanningNotificationKind(rule.kind),
      ),
    },
    {
      key: 'planning',
      label: 'Mon planning',
      rules: rules.rules.value.filter((rule) =>
        isPlanningNotificationKind(rule.kind),
      ),
    },
  ].filter((group) => group.rules.length),
)
const emailRules = computed(() =>
  rules.rules.value.filter((rule) => rule.email),
)
const inboxGroups = computed(() =>
  groupNotificationsByDate(center.items.value, now.value),
)
const rulesById = computed(
  () => new Map(rules.rules.value.map((rule) => [rule.id, rule])),
)
const writesDisabled = computed(
  () => account.writesBlocked.value || rules.saving.value,
)

function selectTab(next: Tab) {
  if (next === tab.value) return
  void navigateTo(
    { query: next === 'alerts' ? { onglet: 'alertes' } : {} },
    { replace: true },
  )
}
function tabKeys(event: KeyboardEvent) {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  const next = tab.value === 'inbox' ? 'alerts' : 'inbox'
  selectTab(next)
  void nextTick(() =>
    document.getElementById(`notifications-tab-${next}`)?.focus(),
  )
}

function ruleDetail(rule: NotificationRule) {
  if (isPlanningNotificationKind(rule.kind))
    return planningRuleDescription(rule.kind)
  const scope = notificationScopeSummary(
    rule.theater_scope,
    notificationRuleTheaterCount(
      rule,
      followedIds.value.length,
      preferredIds.value.length,
    ),
    rule.theater_scope === 'custom'
      ? rule.theater_ids.map((id) => theaterNames.value.get(id) ?? id)
      : [],
  )
  return rule.include_returns ? `${scope} · reprises incluses` : scope
}

function announce(text: string) {
  announcement.value = ''
  void nextTick(() => {
    announcement.value = text
  })
}
function highlight(id: string | null) {
  clearTimeout(highlightTimer)
  highlighted.value = id
  highlightTimer = setTimeout(() => {
    highlighted.value = null
  }, 2000)
}

function openRule(
  rule: NotificationRule | null = null,
  preset: Partial<NotificationRuleDraft> | null = null,
) {
  dialogError.value = ''
  dialog.value = { type: 'rule', rule, preset }
}
function closeDialog() {
  dialog.value = null
  dialogError.value = ''
}

async function submitRule(
  draft: NotificationRuleDraft,
  frequency: DigestFrequency | null,
) {
  const current = dialog.value
  if (current?.type !== 'rule') return
  const id = current.rule?.id
  const before = new Set(rules.rules.value.map((rule) => rule.id))
  dialogError.value = ''
  if (!(await rules.save(draft, id))) {
    dialogError.value = rules.actionError.value
    return
  }
  // Turning email on for a first alert also starts the digest.
  if (frequency) await digest.save(frequency)
  closeDialog()
  announce(id ? 'Alerte enregistrée.' : 'Alerte créée.')
  highlight(
    id ?? rules.rules.value.find((rule) => !before.has(rule.id))?.id ?? null,
  )
}
async function deleteFromDialog() {
  const current = dialog.value
  if (current?.type !== 'rule' || !current.rule) return
  dialogError.value = ''
  if (await rules.remove(current.rule.id)) {
    closeDialog()
    announce('Alerte supprimée.')
  } else dialogError.value = rules.actionError.value
}
async function deleteRule(rule: NotificationRule) {
  listError.value = ''
  if (await rules.remove(rule.id)) announce('Alerte supprimée.')
  else listError.value = rules.actionError.value
}
async function toggleRule(rule: NotificationRule, enabled: boolean) {
  listError.value = ''
  pendingToggles.value = { ...pendingToggles.value, [rule.id]: enabled }
  const saved = await rules.save(
    {
      kind: rule.kind,
      director: rule.director ?? null,
      theater_scope: rule.theater_scope,
      theater_ids: [...rule.theater_ids],
      include_returns: rule.include_returns,
      enabled,
      push: rule.push,
      email: rule.email,
      lead_minutes: rule.lead_minutes ?? null,
    },
    rule.id,
  )
  const { [rule.id]: _done, ...others } = pendingToggles.value
  pendingToggles.value = others
  if (saved) announce(enabled ? 'Alerte activée.' : 'Alerte mise en pause.')
  else listError.value = rules.actionError.value
}
function open(item: AccountNotification) {
  void center.markRead(item)
}
function ruleOf(item: AccountNotification) {
  return item.rule_id ? (rulesById.value.get(item.rule_id) ?? null) : null
}
// Opens the alert's editor from one of its notifications.
function editRuleOf(rule: NotificationRule) {
  void navigateTo(
    { query: { onglet: 'alertes', alerte: rule.id } },
    { replace: true },
  )
}

function loadAll() {
  if (!center.owner.value) return
  now.value = new Date()
  void center.load(true)
  void rules.load()
  void push.load()
  void digest.load()
}
// Start after hydration: loading flags must not differ from the server render.
onMounted(loadAll)
onBeforeUnmount(() => clearTimeout(highlightTimer))
// `?alerte=<id>` opens that alert's editor once the alerts are loaded.
watch(
  () => [singularQueryValue(route.query.alerte), rules.snapshot.value] as const,
  ([id, snapshot]) => {
    if (id === undefined || !snapshot) return
    const rule = rulesById.value.get(id)
    void navigateTo({ query: { onglet: 'alertes' } }, { replace: true })
    if (rule) openRule(rule)
  },
  { immediate: true },
)
// Rules and push devices reload themselves when the owner changes.
watch(center.owner, (owner) => {
  if (!owner) return
  now.value = new Date()
  void center.load(true)
})
</script>

<template>
  <AccountShell
    title="Notifications"
    account-area
    bare-title
    back-to-account
    hide-explore
    hide-logout
  >
    <p class="sr-only" role="status">{{ announcement }}</p>
    <div
      role="tablist"
      aria-label="Notifications"
      class="mb-8 flex border-b-2 border-ink"
      @keydown="tabKeys"
    >
      <button
        id="notifications-tab-inbox"
        type="button"
        role="tab"
        aria-controls="notifications-panel-inbox"
        :aria-selected="tab === 'inbox'"
        :tabindex="tab === 'inbox' ? 0 : -1"
        class="-mb-0.5 min-h-12 border-2 border-b-0 px-4 font-mono text-[0.72rem] font-extrabold uppercase tracking-[0.06em]"
        :class="tab === 'inbox' ? 'border-ink bg-surface' : 'border-transparent text-muted hover:text-ink'"
        @click="selectTab('inbox')"
      >
        Reçues<span v-if="center.unreadCount.value">
          ({{ center.unreadCount.value }})</span
        >
      </button>
      <button
        id="notifications-tab-alerts"
        type="button"
        role="tab"
        aria-controls="notifications-panel-alerts"
        :aria-selected="tab === 'alerts'"
        :tabindex="tab === 'alerts' ? 0 : -1"
        class="-mb-0.5 min-h-12 border-2 border-b-0 px-4 font-mono text-[0.72rem] font-extrabold uppercase tracking-[0.06em]"
        :class="tab === 'alerts' ? 'border-ink bg-surface' : 'border-transparent text-muted hover:text-ink'"
        @click="selectTab('alerts')"
      >
        Alertes<span v-if="rules.snapshot.value">
          ({{ rules.rules.value.length }})</span
        >
      </button>
    </div>

    <section
      v-show="tab === 'inbox'"
      id="notifications-panel-inbox"
      role="tabpanel"
      aria-labelledby="notifications-tab-inbox"
      :aria-busy="center.loading.value"
    >
      <SkeletonStatus
        v-if="center.loading.value && !center.loaded.value"
        label="Chargement des notifications…"
      >
        <NotificationListSkeleton :count="4" />
      </SkeletonStatus>
      <div
        v-else-if="center.error.value && !center.items.value.length"
        class="space-y-4"
      >
        <p role="alert" class="account-alert">{{ center.error.value }}</p>
        <button
          type="button"
          class="account-secondary"
          :disabled="account.writesBlocked.value"
          @click="center.load(true)"
        >
          Réessayer
        </button>
      </div>
      <div v-else-if="!center.items.value.length" class="space-y-4">
        <h2 class="account-heading">Aucune notification</h2>
        <p class="max-w-prose text-sm leading-relaxed">
          Les notifications apparaissent ici quand une de vos alertes se
          déclenche : nouveautés dans vos cinémas, première séance d’un film de
          votre watchlist ou film d’un réalisateur que vous suivez.
        </p>
        <button
          type="button"
          class="account-primary"
          @click="selectTab('alerts')"
        >
          <BellPlus :size="17" aria-hidden="true" />Configurer une alerte
        </button>
      </div>
      <template v-else>
        <div
          v-if="center.unreadCount.value"
          class="-mt-3 mb-1 flex justify-end"
        >
          <button
            type="button"
            class="account-link"
            :disabled="center.pendingRead.value || account.writesBlocked.value"
            @click="center.markAllRead()"
          >
            Tout marquer comme lu
          </button>
        </div>
        <p
          v-if="center.actionError.value"
          role="alert"
          class="account-alert mb-4"
        >
          {{ center.actionError.value }}
        </p>
        <p v-if="listError" role="alert" class="account-alert mb-4">
          {{ listError }}
        </p>
        <div class="space-y-7">
          <section
            v-for="group in inboxGroups"
            :key="group.key"
            :aria-labelledby="`inbox-${group.key}`"
          >
            <h2
              :id="`inbox-${group.key}`"
              class="mb-1.5 pl-7 font-mono text-[0.68rem] font-extrabold tracking-[0.1em] text-muted uppercase sm:pl-8"
            >
              {{ group.label }}
            </h2>
            <ul class="space-y-1">
              <li v-for="item in group.items" :key="item.id">
                <NotificationListItem
                  :item="item"
                  :now="now"
                  :rule="ruleOf(item)"
                  :disabled="writesDisabled"
                  @open="open"
                  @read="open"
                  @edit-rule="editRuleOf"
                  @toggle-rule="toggleRule"
                />
              </li>
            </ul>
          </section>
        </div>
        <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
          <p class="text-sm text-muted">Conservées 90 jours.</p>
          <button
            v-if="center.nextCursor.value"
            type="button"
            class="account-secondary"
            :disabled="center.morePending.value || account.writesBlocked.value"
            @click="center.loadMore()"
          >
            <LoaderCircle
              v-if="center.morePending.value"
              :size="17"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            {{ center.morePending.value ? 'Chargement…' : 'Afficher plus' }}
          </button>
        </div>
        <p
          v-if="center.nextCursor.value && center.error.value"
          role="alert"
          class="account-alert mt-3"
        >
          Impossible de charger la suite. {{ center.error.value }}
        </p>
      </template>
    </section>

    <section
      v-show="tab === 'alerts'"
      id="notifications-panel-alerts"
      role="tabpanel"
      aria-labelledby="notifications-tab-alerts"
      :aria-busy="rules.loading.value || rules.saving.value"
      class="space-y-10"
    >
      <div class="space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="account-heading">Mes alertes</h2>
          <button
            v-if="rules.snapshot.value"
            type="button"
            class="account-primary"
            :disabled="writesDisabled || allKindsAtLimit"
            @click="openRule()"
          >
            <Plus :size="17" aria-hidden="true" />Nouvelle alerte
          </button>
        </div>
        <div v-if="rules.loading.value && !rules.snapshot.value">
          <p role="status" class="sr-only">Chargement des alertes…</p>
          <div
            class="h-32 bg-subtle motion-safe:animate-pulse"
            aria-hidden="true"
          />
        </div>
        <div
          v-else-if="rules.error.value && !rules.snapshot.value"
          class="space-y-4"
        >
          <p role="alert" class="account-alert">{{ rules.error.value }}</p>
          <button
            type="button"
            class="account-secondary"
            :disabled="account.writesBlocked.value"
            @click="rules.load()"
          >
            Réessayer
          </button>
        </div>
        <template v-else-if="rules.snapshot.value">
          <p v-if="allKindsAtLimit" class="text-xs text-muted">
            Nombre maximal d’alertes atteint.
          </p>
          <p v-if="listError" role="alert" class="account-alert">
            {{ listError }}
          </p>
          <section
            v-for="group in groups"
            :key="group.key"
            :aria-labelledby="`alerts-${group.key}`"
          >
            <h3 :id="`alerts-${group.key}`" class="account-label text-muted">
              {{ group.label }}
            </h3>
            <ul class="divide-y divide-ink/15 border-y-2 border-ink bg-surface">
              <NotificationRuleRow
                v-for="rule in group.rules"
                :key="rule.id"
                :rule="rule"
                :title="notificationRuleTitle(rule)"
                :detail="ruleDetail(rule)"
                :enabled="pendingToggles[rule.id] ?? rule.enabled"
                :push="rule.push && push.available.value"
                :email="rule.email && emailAvailable"
                :disabled="writesDisabled"
                :highlighted="highlighted === rule.id"
                @edit="openRule(rule)"
                @toggle="toggleRule(rule, $event)"
                @delete="deleteRule(rule)"
              />
            </ul>
          </section>
          <p
            v-if="!rules.rules.value.length"
            class="border-2 border-dashed border-ink/40 p-6 text-center text-sm text-muted"
          >
            Aucune alerte pour l’instant.
          </p>
          <section
            v-if="suggestions.length"
            aria-labelledby="alerts-suggestions"
          >
            <h3 id="alerts-suggestions" class="account-label text-muted">
              Suggestions
            </h3>
            <ul class="flex flex-wrap gap-2">
              <li v-for="suggestion in suggestions" :key="suggestion.key">
                <button
                  type="button"
                  class="inline-flex min-h-11 items-center gap-2 border-2 border-dashed border-ink px-3 text-left text-sm font-semibold enabled:hover:border-solid enabled:hover:bg-highlight/30 disabled:cursor-not-allowed disabled:opacity-50"
                  :disabled="writesDisabled"
                  @click="openRule(null, { ...suggestion.rule })"
                >
                  <Plus :size="16" class="shrink-0" aria-hidden="true" />
                  {{ suggestion.label }}
                </button>
              </li>
            </ul>
          </section>
        </template>
      </div>

      <section
        v-if="push.available.value || emailAvailable"
        aria-labelledby="alerts-delivery"
      >
        <h2 id="alerts-delivery" class="account-label">Réception</h2>
        <ul
          class="grid border-2 border-ink bg-surface"
          :class="push.available.value && emailAvailable ? 'sm:grid-cols-3' : 'sm:grid-cols-2'"
        >
          <li class="flex min-h-16 items-center gap-3 px-4 py-3">
            <span
              class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
              aria-hidden="true"
              ><Bell :size="16" /></span
            >
            <span class="min-w-0 text-sm">
              <span class="block font-bold">Cloche</span>
              <span class="block text-xs text-muted">Toujours active</span>
            </span>
          </li>
          <li
            v-if="push.available.value"
            class="border-t border-ink/15 sm:border-t-0 sm:border-l"
          >
            <button
              type="button"
              class="flex h-full min-h-16 w-full items-center gap-3 px-4 py-3 text-left hover:bg-highlight/20"
              @click="dialog = { type: 'push' }"
            >
              <span
                class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
                aria-hidden="true"
                ><Smartphone :size="16" /></span
              >
              <span class="min-w-0 flex-1 text-sm">
                <span class="block font-bold">Notifications push</span>
                <span class="block text-xs text-muted">{{
                  push.devices.value.length
                    ? `${push.devices.value.length} appareil${push.devices.value.length > 1 ? 's' : ''}`
                    : 'Non activées'
                }}</span>
              </span>
              <ChevronRight
                :size="18"
                class="shrink-0 text-muted"
                aria-hidden="true"
              />
            </button>
          </li>
          <li
            v-if="emailAvailable"
            class="border-t border-ink/15 sm:border-t-0 sm:border-l"
          >
            <button
              type="button"
              class="flex h-full min-h-16 w-full items-center gap-3 px-4 py-3 text-left hover:bg-highlight/20"
              @click="dialog = { type: 'email' }"
            >
              <span
                class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
                aria-hidden="true"
                ><Mail :size="16" /></span
              >
              <span class="min-w-0 flex-1 text-sm">
                <span class="block font-bold">Résumé par e-mail</span>
                <span class="block text-xs text-muted">{{
                  digestFrequencySummary(digestFrequency ?? 'off')
                }}</span>
              </span>
              <ChevronRight
                :size="18"
                class="shrink-0 text-muted"
                aria-hidden="true"
              />
            </button>
          </li>
        </ul>
        <p
          v-if="digest.error.value && dialog?.type !== 'email'"
          role="alert"
          class="account-alert mt-3"
        >
          {{ digest.error.value }}
        </p>
      </section>

      <NotificationRuleDialog
        v-if="dialog?.type === 'rule' && rules.snapshot.value"
        :rule="dialog.rule"
        :preset="dialog.preset"
        :saving="rules.saving.value"
        :disabled="writesDisabled"
        :error="dialogError"
        :username="username"
        :theaters="catalog"
        :followed-theater-ids="followedIds"
        :preferred-theater-ids="preferredIds"
        :max-custom-theaters="rules.snapshot.value.max_custom_theaters"
        :unavailable-kinds="unavailableKinds"
        :followed-director-ids="followedDirectorIds"
        :reminder-leads="reminderLeads"
        :used-reminder-leads="usedReminderLeads"
        :push="push"
        :digest-frequency="digestFrequency"
        @close="closeDialog"
        @submit="submitRule"
        @delete="deleteFromDialog"
      />
      <AccountDialog
        v-else-if="dialog?.type === 'push'"
        labelledby="push-dialog-title"
        eyebrow="Réception"
        @close="closeDialog"
      >
        <h2 id="push-dialog-title" class="account-heading mt-2 mb-4">
          Notifications push
        </h2>
        <NotificationPushDevices :state="push" />
        <template #footer>
          <button
            type="button"
            class="account-primary ml-auto"
            @click="closeDialog"
          >
            Terminé
          </button>
        </template>
      </AccountDialog>
      <AccountDialog
        v-else-if="dialog?.type === 'email'"
        labelledby="digest-dialog-title"
        eyebrow="Réception"
        @close="closeDialog"
      >
        <h2 id="digest-dialog-title" class="account-heading mt-2 mb-4">
          Résumé par e-mail
        </h2>
        <NotificationDigestSettings :state="digest" :rules="emailRules" />
        <template #footer>
          <button
            type="button"
            class="account-primary ml-auto"
            @click="closeDialog"
          >
            Terminé
          </button>
        </template>
      </AccountDialog>
    </section>
  </AccountShell>
</template>
