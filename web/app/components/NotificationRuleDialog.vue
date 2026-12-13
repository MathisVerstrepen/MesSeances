<script setup lang="ts">
import {
  Bell,
  BellRing,
  Check,
  ChevronLeft,
  ChevronRight,
  Film,
  LoaderCircle,
  Mail,
  Search,
  Smartphone,
  Trash2,
  X,
} from '@lucide/vue'
import type {
  DigestFrequency,
  DirectorSearchResult,
  NotificationDirector,
  NotificationKind,
  NotificationRule,
  NotificationRuleDraft,
  NotificationScope,
} from '~/types/notifications'
import { accountErrorMessage } from '~/utils/accountState'
import {
  DIGEST_FREQUENCIES,
  digestFrequencySummary,
  filterNotificationTheaters,
  isPlanningNotificationKind,
  nameList,
  type NotificationRuleStep,
  notificationKindLabel,
  notificationRuleSentence,
  notificationRuleSteps,
  notificationScopePhrase,
  ofName,
  PLANNING_NOTIFICATION_KINDS,
  planningLeadLabel,
  planningReminderExample,
  type UnavailableNotificationKind,
} from '~/utils/notifications'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

type CinemaScope = Exclude<NotificationScope, 'none'>

// Guided creation of an alert, one question per step; editing opens directly
// on the summary, where each part of the sentence leads back to its step.
const props = defineProps<{
  /** Alert being edited; a new alert otherwise. */
  rule?: NotificationRule | null
  /** Starting values of a suggested alert, opened on its summary. */
  preset?: Partial<NotificationRuleDraft> | null
  saving: boolean
  disabled: boolean
  /** Error of the last save or delete. */
  error?: string
  username: string
  theaters: readonly { id: string; name: string; city: string }[]
  followedTheaterIds: readonly string[]
  preferredTheaterIds: readonly string[]
  maxCustomTheaters: number
  /** Types that cannot be created now, and why. */
  unavailableKinds: readonly UnavailableNotificationKind[]
  /** Directors that already have an alert. */
  followedDirectorIds: readonly string[]
  /** Delays a planning reminder can use, in minutes. */
  reminderLeads: readonly number[]
  /** Delays already used by another planning reminder. */
  usedReminderLeads: readonly number[]
  push: ReturnType<typeof useWebPush>
  /** Current digest frequency, or null when email is unavailable. */
  digestFrequency: DigestFrequency | null
}>()
const emit = defineEmits<{
  close: []
  submit: [rule: NotificationRuleDraft, digest: DigestFrequency | null]
  delete: []
}>()

const FAMILIES = [
  {
    label: 'À l’affiche',
    kinds: ['cinema_activity', 'watchlist_screening', 'director_screening'],
  },
  { label: 'Mon planning', kinds: PLANNING_NOTIFICATION_KINDS },
] as const
const KIND_DESCRIPTIONS = {
  cinema_activity: 'Chaque nouveau film dans vos cinémas.',
  watchlist_screening: 'Dès qu’un film attendu est programmé.',
  director_screening: 'Ses films à l’affiche, ressorties comprises.',
  planning_reminder: 'De 15 min à la veille de vos séances.',
  planning_change: 'Le cinéma déplace ou retire une de vos séances.',
  planning_summary: 'Vos séances du jour, chaque matin à 7h30.',
} satisfies Record<NotificationKind, string>
const STEP_LABELS = {
  type: 'Type',
  director: 'Réalisateur',
  lead: 'Délai',
  cinemas: 'Cinémas',
  channels: 'Réception',
} satisfies Record<NotificationRuleStep, string>
const DIGEST_CHOICES = DIGEST_FREQUENCIES.filter(
  (option) => option.value !== 'off',
)

const uid = useId()
const titleId = `${uid}-title`
const api = useAccountApi()
const shell = ref<{ scrollToTop: () => void } | null>(null)
const heading = ref<HTMLElement | null>(null)
const directorInput = ref<HTMLInputElement | null>(null)

const editing = computed(() => !!props.rule)
const initial = props.rule ?? props.preset ?? null
const firstFreeLead =
  props.reminderLeads.find(
    (lead) => lead === 60 && !props.usedReminderLeads.includes(lead),
  ) ??
  props.reminderLeads.find((lead) => !props.usedReminderLeads.includes(lead)) ??
  60
const defaultScope: CinemaScope = props.followedTheaterIds.length
  ? 'followed'
  : props.preferredTheaterIds.length
    ? 'preferred'
    : 'followed'

const kind = ref<NotificationKind | null>(initial?.kind ?? null)
const step = ref<NotificationRuleStep>(initial?.kind ? 'channels' : 'type')
const director = ref<NotificationDirector | null>(
  initial?.director ? { ...initial.director } : null,
)
const leadMinutes = ref(initial?.lead_minutes ?? firstFreeLead)
// A delay is only shown as chosen once picked, or when it came with the alert.
const leadChosen = ref(!!initial?.lead_minutes)
const scope = ref<CinemaScope>(
  initial?.theater_scope && initial.theater_scope !== 'none'
    ? initial.theater_scope
    : defaultScope,
)
const custom = ref<string[]>([...(initial?.theater_ids ?? [])])
const includeReturns = ref(initial?.include_returns ?? false)
const pushOn = ref(initial?.push ?? props.push.devices.value.length > 0)
const emailOn = ref(initial?.email ?? false)
const digestChoice = ref<Exclude<DigestFrequency, 'off'>>('weekly')
const formError = ref('')
const confirmingDelete = ref(false)

const steps = computed(() =>
  kind.value ? notificationRuleSteps(kind.value) : null,
)
const progress = computed(() => {
  // Before a type is chosen, the middle steps are still unknown.
  const list: (NotificationRuleStep | null)[] = steps.value
    ? [...steps.value]
    : ['type', null, 'channels']
  const current = list.indexOf(step.value)
  return list.map((value, index) => ({
    key: value ?? `pending-${index}`,
    step: value,
    label: value ? STEP_LABELS[value] : '…',
    state: index < current ? 'done' : index === current ? 'current' : 'todo',
  }))
})
const title = computed(() => {
  if (step.value === 'type') return 'Que voulez-vous surveiller ?'
  if (step.value === 'director') return 'Quel réalisateur ?'
  if (step.value === 'lead') return 'Combien de temps avant ?'
  if (step.value === 'cinemas') return 'Dans quels cinémas ?'
  return editing.value ? 'Votre alerte' : 'Comment vous prévenir ?'
})
const hint = computed(() => {
  if (step.value === 'director')
    return 'Ses nouveaux films et ses ressorties dans vos cinémas.'
  if (step.value === 'lead')
    return 'Un rappel avant chaque séance de votre planning.'
  if (step.value !== 'cinemas') return ''
  if (kind.value === 'cinema_activity')
    return 'Les nouveaux films programmés dans ces cinémas.'
  if (kind.value === 'director_screening' && director.value)
    return `Dès qu’un film ${ofName(director.value.name)} y est programmé.`
  return 'Dès qu’un film de votre watchlist y est programmé.'
})

function unavailable(value: NotificationKind) {
  return (
    props.unavailableKinds.find((item) => item.kind === value)?.reason ?? ''
  )
}

function goTo(target: NotificationRuleStep) {
  formError.value = ''
  confirmingDelete.value = false
  step.value = target
}

function advance() {
  const list = steps.value
  if (editing.value || !list) return goTo('channels')
  goTo(list[list.indexOf(step.value) + 1] ?? 'channels')
}

function back() {
  const list = steps.value
  if (editing.value || !list) return goTo('channels')
  goTo(list[Math.max(0, list.indexOf(step.value) - 1)] ?? 'type')
}

function fail(message: string, target?: NotificationRuleStep) {
  if (target && target !== step.value) goTo(target)
  formError.value = message
}

function chooseKind(value: NotificationKind) {
  kind.value = value
  advance()
}

// Each step starts at its top, announced by its question.
watch(step, async (value) => {
  await nextTick()
  shell.value?.scrollToTop()
  if (value === 'director' && !director.value)
    directorInput.value?.focus({ preventScroll: true })
  else heading.value?.focus({ preventScroll: true })
})
onMounted(() => heading.value?.focus({ preventScroll: true }))

/* Director */
const directorQuery = ref('')
const directorResults = ref<DirectorSearchResult[]>([])
const directorSearching = ref(false)
const directorSearchError = ref('')
const directorSearched = ref('')
let directorRequest = 0

async function searchDirectors() {
  const query = directorQuery.value.trim()
  if (query.length < 2 || !props.username) return
  const current = ++directorRequest
  directorSearching.value = true
  directorSearchError.value = ''
  try {
    const result = await api.searchNotificationDirectors({
      expected_username: props.username,
      query,
    })
    if (current !== directorRequest) return
    directorResults.value = result.directors
    directorSearched.value = query
  } catch (cause) {
    if (current !== directorRequest) return
    directorResults.value = []
    directorSearchError.value = accountErrorMessage(cause)
  } finally {
    if (current === directorRequest) directorSearching.value = false
  }
}

function chooseDirector(result: DirectorSearchResult) {
  if (props.followedDirectorIds.includes(result.id)) return
  director.value = { id: result.id, name: result.name }
  advance()
}

/* Reminder delay */
const usedLeads = computed(() => new Set(props.usedReminderLeads))
const previewLead = ref<number | null>(null)
const shownLead = computed(() => previewLead.value ?? leadMinutes.value)

function chooseLead(value: number) {
  if (usedLeads.value.has(value)) return
  leadMinutes.value = value
  leadChosen.value = true
  advance()
}

/* Cinemas */
const query = ref('')
const byId = computed(
  () => new Map(props.theaters.map((theater) => [theater.id, theater])),
)
function namesOf(ids: readonly string[]) {
  return ids.flatMap((id) => {
    const name = byId.value.get(id)?.name
    return name ? [name] : []
  })
}
const scopeOptions = computed(() => [
  {
    value: 'followed' as const,
    label: 'Mes cinémas suivis',
    count: props.followedTheaterIds.length,
    detail: props.followedTheaterIds.length
      ? nameList(
          namesOf(props.followedTheaterIds),
          props.followedTheaterIds.length,
          3,
        )
      : 'Aucun cinéma suivi pour l’instant.',
  },
  {
    value: 'preferred' as const,
    label: 'Mes cinémas sélectionnés',
    count: props.preferredTheaterIds.length,
    detail: props.preferredTheaterIds.length
      ? nameList(
          namesOf(props.preferredTheaterIds),
          props.preferredTheaterIds.length,
          3,
        )
      : 'Aucun cinéma sélectionné pour l’instant.',
  },
  {
    value: 'custom' as const,
    label: 'Choisir des cinémas',
    count:
      scope.value === 'custom' && custom.value.length
        ? custom.value.length
        : null,
    detail: 'Une liste propre à cette alerte.',
  },
])
const results = computed(() =>
  filterNotificationTheaters(props.theaters, query.value, 20),
)
const selected = computed(() =>
  custom.value.map(
    (id) => byId.value.get(id) ?? { id, name: id, city: 'Cinéma indisponible' },
  ),
)
const customFull = computed(
  () => custom.value.length >= props.maxCustomTheaters,
)
const scopeCount = computed(() => {
  if (scope.value === 'followed') return props.followedTheaterIds.length
  if (scope.value === 'preferred') return props.preferredTheaterIds.length
  return custom.value.length
})
const scopeWarning = computed(() => {
  if (scope.value === 'followed' && !props.followedTheaterIds.length)
    return 'Vous ne suivez encore aucun cinéma : cette alerte ne se déclenchera pas tant que vous n’en suivez pas.'
  if (scope.value === 'preferred' && !props.preferredTheaterIds.length)
    return 'Aucun cinéma n’est sélectionné : cette alerte ne se déclenchera pas tant que votre sélection est vide.'
  return ''
})

function toggleTheater(id: string, checked: boolean) {
  formError.value = ''
  if (!checked) {
    custom.value = custom.value.filter((value) => value !== id)
    return
  }
  if (custom.value.includes(id) || customFull.value) return
  custom.value = [...custom.value, id]
}

function confirmCinemas() {
  if (scope.value === 'custom' && !custom.value.length)
    return fail('Choisissez au moins un cinéma.')
  advance()
}

/* Delivery */
const pushAvailable = computed(() => props.push.available.value)
const pushDevices = computed(() => props.push.devices.value.length)
const pushCanEnable = computed(
  () =>
    props.push.support.value === 'supported' &&
    props.push.permission.value !== 'denied',
)
const pushDetail = computed(() => {
  const count = pushDevices.value
  if (count)
    return count === 1 ? 'Sur votre appareil' : `Sur vos ${count} appareils`
  if (props.push.support.value === 'install-required')
    return 'Sur iPhone et iPad, ajoutez d’abord MesSeances à l’écran d’accueil.'
  if (props.push.support.value === 'unsupported')
    return 'Non pris en charge par ce navigateur.'
  if (props.push.permission.value === 'denied')
    return 'Bloquées dans les réglages du navigateur.'
  return 'Pas encore activé sur cet appareil'
})
const emailAvailable = computed(() => props.digestFrequency !== null)
// Push turns on with the first device activated from here.
watch(pushDevices, (count, previous) => {
  if (count > 0 && previous === 0) pushOn.value = true
})

const sentence = computed(() =>
  kind.value
    ? notificationRuleSentence({
        kind: kind.value,
        director: director.value,
        lead_minutes: leadMinutes.value,
        include_returns: includeReturns.value,
        cinemas: notificationScopePhrase(
          scope.value,
          scopeCount.value,
          namesOf(custom.value),
        ),
      })
    : [],
)

// The type and the director of an existing alert cannot change.
function editable(target: NotificationRuleStep | undefined) {
  if (!target) return false
  return !editing.value || target === 'cinemas' || target === 'lead'
}

function submit() {
  const value = kind.value
  if (!value) return goTo('type')
  if (value === 'director_screening') {
    if (!director.value) return fail('Choisissez un réalisateur.', 'director')
    if (!editing.value && props.followedDirectorIds.includes(director.value.id))
      return fail('Une alerte existe déjà pour ce réalisateur.', 'director')
  }
  if (value === 'planning_reminder' && usedLeads.value.has(leadMinutes.value))
    return fail('Un rappel avec ce délai existe déjà.', 'lead')
  const planning = isPlanningNotificationKind(value)
  if (!planning && scope.value === 'custom' && !custom.value.length)
    return fail('Choisissez au moins un cinéma.', 'cinemas')
  const email = emailAvailable.value && emailOn.value
  emit(
    'submit',
    {
      kind: value,
      director: value === 'director_screening' ? director.value : null,
      theater_scope: planning ? 'none' : scope.value,
      theater_ids:
        !planning && scope.value === 'custom' ? [...custom.value] : [],
      include_returns: value === 'cinema_activity' && includeReturns.value,
      enabled: props.rule?.enabled ?? true,
      push: pushAvailable.value && pushOn.value,
      email,
      lead_minutes: value === 'planning_reminder' ? leadMinutes.value : null,
    },
    email && props.digestFrequency === 'off' ? digestChoice.value : null,
  )
}
</script>

<template>
  <AccountDialog
    ref="shell"
    :labelledby="titleId"
    :eyebrow="editing ? 'Modifier l’alerte' : 'Nouvelle alerte'"
    size="lg"
    @close="emit('close')"
  >
    <template v-if="!editing" #header>
      <ol class="flex gap-1.5 px-4 sm:px-6" aria-label="Étapes">
        <li
          v-for="item in progress"
          :key="item.key"
          class="min-w-0 flex-1"
          :aria-current="item.state === 'current' ? 'step' : undefined"
        >
          <button
            v-if="item.state === 'done' && item.step"
            type="button"
            class="group flex w-full flex-col gap-1 text-left"
            :aria-label="`Revenir à l’étape ${item.label}`"
            @click="goTo(item.step)"
          >
            <span class="h-2 border-2 border-ink bg-ink" />
            <span
              class="truncate font-mono text-[0.62rem] font-bold uppercase tracking-[0.08em] text-muted group-hover:text-ink group-hover:underline"
              >{{
                item.label
              }}</span
            >
          </button>
          <div v-else class="flex flex-col gap-1">
            <span
              class="h-2 border-2 border-ink"
              :class="item.state === 'current' ? 'bg-highlight' : 'bg-surface'"
            />
            <span
              class="truncate font-mono text-[0.62rem] font-bold uppercase tracking-[0.08em]"
              :class="item.state === 'current' ? 'text-ink' : 'text-muted'"
              >{{
                item.label
              }}</span
            >
          </div>
        </li>
      </ol>
    </template>

    <h2
      :id="titleId"
      ref="heading"
      tabindex="-1"
      class="mt-2 [font-family:'Noto_Sans_Variable',sans-serif] text-[1.7rem] font-black leading-tight tracking-[-0.05em] outline-none focus:ring-0 sm:text-[2rem]"
    >
      {{ title }}
    </h2>
    <p v-if="hint" class="mt-1 text-sm text-muted">{{ hint }}</p>

    <div v-if="step === 'type'" class="mt-5 space-y-5">
      <section
        v-for="family in FAMILIES"
        :key="family.label"
        :aria-labelledby="`${uid}-${family.kinds[0]}`"
      >
        <h3 :id="`${uid}-${family.kinds[0]}`" class="account-label text-muted">
          {{ family.label }}
        </h3>
        <ul class="grid gap-2 sm:grid-cols-3">
          <li v-for="option in family.kinds" :key="option">
            <button
              type="button"
              class="flex h-full w-full items-center gap-3 border-2 border-ink bg-surface p-3 text-left transition enabled:hover:bg-highlight/20 enabled:hover:shadow-[4px_4px_0_#27272a] disabled:cursor-not-allowed disabled:opacity-50 sm:flex-col sm:items-start sm:gap-2 motion-safe:enabled:hover:-translate-x-0.5 motion-safe:enabled:hover:-translate-y-0.5"
              :class="kind === option ? 'bg-highlight/30' : ''"
              :disabled="disabled || !!unavailable(option)"
              @click="chooseKind(option)"
            >
              <NotificationKindIcon :kind="option" />
              <span class="min-w-0">
                <span class="block font-extrabold">{{
                  notificationKindLabel(option)
                }}</span>
                <span class="mt-0.5 block text-xs leading-snug text-muted">{{
                  unavailable(option) || KIND_DESCRIPTIONS[option]
                }}</span>
              </span>
            </button>
          </li>
        </ul>
      </section>
    </div>

    <div v-else-if="step === 'director'" class="mt-5 space-y-4">
      <p v-if="director" class="flex flex-wrap items-center gap-2 text-sm">
        Réalisateur choisi :
        <span class="border-2 border-ink bg-highlight px-2 py-0.5 font-bold">{{
          director.name
        }}</span>
      </p>
      <form class="flex gap-2" role="search" @submit.prevent="searchDirectors">
        <label :for="`${uid}-director`" class="sr-only"
          >Nom du réalisateur</label
        >
        <div class="relative min-w-0 flex-1">
          <Search
            :size="18"
            class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <input
            :id="`${uid}-director`"
            ref="directorInput"
            v-model="directorQuery"
            type="search"
            autocomplete="off"
            minlength="2"
            maxlength="200"
            class="account-input w-full pl-10!"
            placeholder="Nom du réalisateur"
            :disabled="disabled"
          >
        </div>
        <button
          type="submit"
          class="account-secondary shrink-0"
          :disabled="disabled || directorSearching || directorQuery.trim().length < 2"
        >
          <LoaderCircle
            v-if="directorSearching"
            :size="17"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          Rechercher
        </button>
      </form>
      <p v-if="directorSearchError" role="alert" class="account-alert">
        {{ directorSearchError }}
      </p>
      <ul
        v-if="directorResults.length"
        aria-label="Réalisateurs trouvés"
        class="divide-y divide-ink/15 border-2 border-ink bg-surface"
      >
        <li v-for="result in directorResults" :key="result.id">
          <button
            type="button"
            class="flex min-h-12 w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm enabled:hover:bg-highlight/20 disabled:cursor-not-allowed disabled:opacity-60"
            :disabled="disabled || followedDirectorIds.includes(result.id)"
            @click="chooseDirector(result)"
          >
            <span class="font-semibold">{{ result.name }}</span>
            <span class="flex shrink-0 items-center gap-1 text-xs text-muted">
              {{
                followedDirectorIds.includes(result.id)
                  ? 'Déjà suivi'
                  : result.movie_count
                    ? `${result.movie_count} film${result.movie_count > 1 ? 's' : ''} sur MesSeances`
                    : ''
              }}
              <ChevronRight
                v-if="!followedDirectorIds.includes(result.id)"
                :size="16"
                aria-hidden="true"
              />
            </span>
          </button>
        </li>
      </ul>
      <p
        v-else-if="directorSearched && !directorSearching && !directorSearchError"
        class="text-sm text-muted"
        role="status"
      >
        Aucun réalisateur trouvé pour « {{ directorSearched }} ».
      </p>
    </div>

    <div v-else-if="step === 'lead'" class="mt-5 space-y-4">
      <ul class="grid grid-cols-3 gap-2">
        <li v-for="lead in reminderLeads" :key="lead">
          <button
            type="button"
            class="flex min-h-18 w-full flex-col items-center justify-center gap-0.5 border-2 border-ink px-1 py-3 text-center transition enabled:hover:bg-highlight/20 enabled:hover:shadow-[4px_4px_0_#27272a] disabled:cursor-not-allowed disabled:opacity-40 motion-safe:enabled:hover:-translate-x-0.5 motion-safe:enabled:hover:-translate-y-0.5"
            :class="leadChosen && leadMinutes === lead && !usedLeads.has(lead) ? 'bg-highlight' : 'bg-surface'"
            :disabled="disabled || usedLeads.has(lead)"
            @click="chooseLead(lead)"
            @mouseenter="previewLead = lead"
            @mouseleave="previewLead = null"
            @focus="previewLead = lead"
            @blur="previewLead = null"
          >
            <span class="text-xl font-black tracking-[-0.04em] sm:text-2xl">{{
              planningLeadLabel(lead)
            }}</span>
            <span v-if="usedLeads.has(lead)" class="text-xs text-muted"
              >déjà créé</span
            >
            <span v-else-if="lead === 1440" class="text-xs text-muted"
              >la veille</span
            >
          </button>
        </li>
      </ul>
      <p
        class="flex flex-wrap items-center gap-x-3 gap-y-1 bg-ink/5 px-3 py-2.5 text-sm text-muted"
      >
        <span class="flex items-center gap-1.5">
          <BellRing :size="16" aria-hidden="true" />
          <span
            >Rappel
            <strong class="text-ink">{{
              planningReminderExample(shownLead)
            }}</strong></span
          >
        </span>
        <span
          aria-hidden="true"
          class="h-0.5 min-w-6 flex-1 bg-[repeating-linear-gradient(90deg,#27272a_0_6px,transparent_6px_10px)]"
        />
        <span class="flex items-center gap-1.5">
          <Film :size="16" aria-hidden="true" />
          <span>Séance à <strong class="text-ink">20h15</strong></span>
        </span>
      </p>
    </div>

    <div v-else-if="step === 'cinemas'" class="mt-5 space-y-4">
      <fieldset :disabled="disabled">
        <legend class="sr-only">Cinémas concernés</legend>
        <div class="divide-y divide-ink/15 border-2 border-ink bg-surface">
          <label
            v-for="option in scopeOptions"
            :key="option.value"
            class="flex cursor-pointer items-start gap-3 p-3 hover:bg-ink/5 has-checked:bg-highlight/30"
          >
            <input
              v-model="scope"
              type="radio"
              :name="`${uid}-scope`"
              :value="option.value"
              class="mt-1 size-4 shrink-0 accent-ink"
            >
            <span class="min-w-0 text-sm">
              <span class="font-bold">{{ option.label }}</span>
              <span
                v-if="option.count !== null"
                class="ml-1.5 border-2 border-ink bg-surface px-1.5 font-mono text-[0.65rem] font-bold"
                >{{
                  option.count
                }}</span
              >
              <span
                class="mt-0.5 block text-xs text-muted [overflow-wrap:anywhere]"
                >{{
                  option.detail
                }}</span
              >
            </span>
          </label>
        </div>
      </fieldset>
      <p v-if="scopeWarning" role="status">{{ scopeWarning }}</p>

      <div v-if="scope === 'custom'" class="space-y-3">
        <label :for="`${uid}-search`" class="account-label"
          >Rechercher un cinéma ({{ custom.length }}/{{
            maxCustomTheaters
          }})</label
        >
        <div class="relative">
          <Search
            :size="18"
            class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <input
            :id="`${uid}-search`"
            v-model="query"
            type="search"
            autocomplete="off"
            class="account-input w-full pl-10!"
            placeholder="Nom ou ville"
            :disabled="disabled"
          >
        </div>
        <ul
          v-if="selected.length"
          aria-label="Cinémas choisis"
          class="flex flex-wrap gap-2"
        >
          <li v-for="theater in selected" :key="theater.id">
            <button
              type="button"
              class="inline-flex min-h-9 items-center gap-1.5 border-2 border-ink bg-highlight px-2 text-xs font-semibold hover:bg-primary-soft"
              :aria-label="`Retirer ${theaterDisplayName(theater)}`"
              :disabled="disabled"
              @click="toggleTheater(theater.id, false)"
            >
              {{ theaterDisplayName(theater) }}
              <X :size="14" aria-hidden="true" />
            </button>
          </li>
        </ul>
        <ul
          v-if="results.length"
          aria-label="Résultats"
          class="divide-y divide-ink/15 border-2 border-ink bg-surface"
        >
          <li v-for="theater in results" :key="theater.id">
            <label
              class="flex min-h-11 cursor-pointer items-center gap-3 px-3 py-2 text-sm hover:bg-ink/5 has-disabled:cursor-not-allowed has-disabled:opacity-60"
            >
              <input
                type="checkbox"
                class="size-4 shrink-0 accent-ink"
                :checked="custom.includes(theater.id)"
                :disabled="disabled || (customFull && !custom.includes(theater.id))"
                @change="toggleTheater(theater.id, ($event.target as HTMLInputElement).checked)"
              >
              <span class="min-w-0">
                <!-- The city follows: the raw name stays unambiguous here. -->
                <span class="font-semibold">{{ theater.name }}</span>
                <span class="text-muted"> · {{ theater.city }}</span>
              </span>
            </label>
          </li>
        </ul>
        <p v-else-if="query.trim()" class="text-sm text-muted">
          Aucun cinéma ne correspond à cette recherche.
        </p>
        <p v-if="customFull" class="text-xs text-muted">
          Nombre maximal de cinémas atteint pour cette alerte.
        </p>
      </div>

      <div
        v-if="kind === 'cinema_activity'"
        class="flex items-center justify-between gap-3 border-2 border-ink bg-surface p-3"
      >
        <span class="text-sm">
          <span class="block font-bold">Inclure les reprises</span>
          <span class="block text-xs text-muted"
            >Films de retour à l’affiche après au moins 28 jours sans
            séance.</span
          >
        </span>
        <ToggleSwitch
          v-model="includeReturns"
          label="Inclure les reprises"
          :disabled="disabled"
        />
      </div>
    </div>

    <div v-else class="mt-5 space-y-4">
      <div class="flex gap-3 border-2 border-ink bg-highlight/25 p-4">
        <BellRing :size="20" class="mt-1 shrink-0" aria-hidden="true" />
        <p class="text-base font-medium leading-relaxed">
          <template v-for="(part, index) in sentence" :key="index">
            <button
              v-if="editable(part.step)"
              type="button"
              class="font-extrabold underline decoration-highlight decoration-[3px] underline-offset-4 hover:bg-highlight"
              @click="part.step && goTo(part.step)"
            >
              {{ part.text }}<span class="sr-only"> (modifier)</span>
            </button>
            <strong v-else-if="part.step" class="font-extrabold">{{
              part.text
            }}</strong>
            <template v-else>{{ part.text }}</template>
          </template>
        </p>
      </div>
      <p
        v-if="!editing && kind && !isPlanningNotificationKind(kind)"
        class="text-xs text-muted"
      >
        Seules les programmations détectées à partir de maintenant déclenchent
        l’alerte.
      </p>

      <ul
        aria-label="Moyens de réception"
        class="divide-y divide-ink/15 border-2 border-ink bg-surface"
      >
        <li class="flex min-h-14 items-center gap-3 px-3 py-2">
          <span
            class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
            aria-hidden="true"
            ><Bell :size="16" /></span
          >
          <span class="min-w-0 flex-1 text-sm">
            <span class="block font-bold">Dans la cloche</span>
            <span class="block text-xs text-muted">En haut de MesSeances</span>
          </span>
          <span
            class="flex items-center gap-1 px-1 font-mono text-[0.65rem] font-bold uppercase tracking-[0.06em] text-muted"
            ><Check :size="14" aria-hidden="true" />Toujours</span
          >
        </li>
        <li
          v-if="pushAvailable"
          class="flex min-h-14 items-center gap-3 px-3 py-2"
        >
          <span
            class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
            aria-hidden="true"
            ><Smartphone :size="16" /></span
          >
          <span class="min-w-0 flex-1 text-sm">
            <span class="block font-bold">Notification push</span>
            <span class="block text-xs text-muted">{{ pushDetail }}</span>
          </span>
          <ToggleSwitch
            v-if="pushDevices"
            v-model="pushOn"
            label="Notification push"
            :disabled="disabled"
          />
          <button
            v-else-if="pushCanEnable"
            type="button"
            class="inline-flex min-h-11 shrink-0 items-center gap-2 border-2 border-ink bg-surface px-3 font-mono text-[0.68rem] font-extrabold uppercase tracking-[0.06em] enabled:hover:bg-highlight disabled:cursor-not-allowed disabled:opacity-50"
            :disabled="disabled || !!push.busy.value"
            @click="push.enable()"
          >
            <LoaderCircle
              v-if="push.busy.value === 'enable'"
              :size="15"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            Activer
          </button>
        </li>
        <li
          v-if="emailAvailable"
          class="flex min-h-14 items-center gap-3 px-3 py-2"
        >
          <span
            class="grid size-8 shrink-0 place-items-center border-2 border-ink bg-ink/5"
            aria-hidden="true"
            ><Mail :size="16" /></span
          >
          <span class="min-w-0 flex-1 text-sm">
            <span class="block font-bold">Résumé par e-mail</span>
            <span class="block text-xs text-muted">{{
              digestFrequency === 'off'
                ? 'Résumé désactivé pour l’instant'
                : digestFrequencySummary(digestFrequency ?? 'off')
            }}</span>
          </span>
          <ToggleSwitch
            v-model="emailOn"
            label="Résumé par e-mail"
            :disabled="disabled"
          />
        </li>
        <li
          v-if="emailAvailable && emailOn && digestFrequency === 'off'"
          class="bg-ink/5 px-3 py-3 sm:pl-14"
        >
          <fieldset :disabled="disabled">
            <legend class="mb-2 text-sm font-semibold">
              Fréquence du résumé
            </legend>
            <div class="inline-flex flex-wrap border-2 border-ink bg-surface">
              <label
                v-for="option in DIGEST_CHOICES"
                :key="option.value"
                class="cursor-pointer border-l-2 border-ink px-3 py-1.5 text-sm font-bold first:border-l-0 hover:bg-highlight/30 has-checked:bg-ink has-checked:text-white has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink"
              >
                <input
                  v-model="digestChoice"
                  type="radio"
                  class="sr-only"
                  :name="`${uid}-digest`"
                  :value="option.value"
                >
                {{ option.label }}
              </label>
            </div>
            <p class="mt-2 text-xs text-muted">
              {{
                DIGEST_CHOICES.find((option) => option.value === digestChoice)?.hint
              }}
              Ce réglage vaut pour toutes les alertes.
            </p>
          </fieldset>
        </li>
      </ul>
      <p
        v-if="pushAvailable && push.error.value"
        role="alert"
        class="account-alert"
      >
        {{ push.error.value }}
      </p>
    </div>

    <p v-if="formError || error" role="alert" class="account-alert mt-4">
      {{ formError || error }}
    </p>

    <template v-if="editing || step !== 'type'" #footer>
      <button
        v-if="!editing"
        type="button"
        class="account-link gap-1"
        @click="back"
      >
        <ChevronLeft :size="16" aria-hidden="true" />Retour
      </button>
      <button
        v-else-if="step !== 'channels'"
        type="button"
        class="account-link gap-1"
        @click="goTo('channels')"
      >
        <ChevronLeft :size="16" aria-hidden="true" />Récapitulatif
      </button>
      <template v-else-if="confirmingDelete">
        <button
          type="button"
          class="account-danger"
          :disabled="disabled || saving"
          @click="emit('delete')"
        >
          Confirmer la suppression
        </button>
        <button
          type="button"
          class="account-link"
          @click="confirmingDelete = false"
        >
          Annuler
        </button>
      </template>
      <button
        v-else
        type="button"
        class="account-link gap-1 text-primary"
        :disabled="disabled"
        @click="confirmingDelete = true"
      >
        <Trash2 :size="15" aria-hidden="true" />Supprimer
      </button>

      <button
        v-if="step === 'director' && director"
        type="button"
        class="account-primary ml-auto"
        @click="advance"
      >
        Continuer<ChevronRight :size="17" aria-hidden="true" />
      </button>
      <button
        v-else-if="step === 'cinemas'"
        type="button"
        class="account-primary ml-auto"
        :disabled="disabled"
        @click="confirmCinemas"
      >
        {{ editing ? 'Valider' : 'Continuer'
        }}<ChevronRight :size="17" aria-hidden="true" />
      </button>
      <button
        v-else-if="step === 'channels'"
        type="button"
        class="account-primary ml-auto"
        :disabled="disabled || saving"
        @click="submit"
      >
        {{
          saving
            ? 'Enregistrement…'
            : editing
              ? 'Enregistrer'
              : 'Créer l’alerte'
        }}
      </button>
    </template>
  </AccountDialog>
</template>
