<script setup lang="ts">
import { ArrowLeft, Check, Copy, X } from '@lucide/vue'
import type { AdminAccountItem } from '~/types/api'
import {
  adminAccountDeadline,
  describeAdminAccountAccess,
} from '~/utils/adminAccountAccess'
import { formatAdminAccountLongDate } from '~/utils/adminAccounts'

const props = defineProps<{
  account: AdminAccountItem
  /** Beside the list, else over the page with a way back. */
  beside: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const copied = ref<'done' | 'failed' | null>(null)
watch(
  () => props.account.email,
  () => {
    copied.value = null
  },
)

async function copyEmail() {
  const { email } = props.account
  let result: 'done' | 'failed' = 'done'
  try {
    await navigator.clipboard.writeText(email)
  } catch {
    result = 'failed'
  }
  if (props.account.email === email) copied.value = result
}

interface Step {
  label: string
  tone: 'done' | 'missing' | 'deadline' | 'expired'
  date?: string
  name?: string
}

const steps = computed(() => {
  const { account } = props
  const list: Step[] = [
    {
      label: 'Inscription',
      tone: 'done',
      date: formatAdminAccountLongDate(account.created_at),
    },
  ]
  list.push(
    account.email_verified_at
      ? {
          label: 'E-mail vérifié',
          tone: 'done',
          date: formatAdminAccountLongDate(account.email_verified_at),
        }
      : { label: 'E-mail non vérifié', tone: 'missing' },
    account.username
      ? { label: 'Pseudo', tone: 'done', name: account.username }
      : { label: 'Pseudo non choisi', tone: 'missing' },
  )
  if (account.state !== 'complete') {
    const expired = account.state === 'expired'
    list.push({
      label: expired ? 'Expirée' : 'Effacement prévu',
      tone: expired ? 'expired' : 'deadline',
      date: formatAdminAccountLongDate(adminAccountDeadline(account)),
    })
  }
  return list
})
const access = computed(() => describeAdminAccountAccess(props.account))

const markers = {
  done: 'border-ink bg-ink',
  missing: 'border-line-hover bg-surface',
  deadline: 'border-ink bg-amber-200',
  expired: 'border-primary bg-primary',
}
const texts = {
  done: '',
  missing: 'text-muted',
  deadline: '',
  expired: 'text-primary',
}
</script>

<template>
  <div
    class="sticky top-0 z-1 flex min-h-[58px] items-center gap-2 border-b-2 border-ink bg-highlight py-1.5 pr-1.5"
    :class="beside ? 'pl-[18px]' : 'pl-1'"
  >
    <button
      v-if="!beside"
      type="button"
      class="grid size-11 shrink-0 cursor-pointer place-items-center hover:text-primary"
      aria-label="Retour à la liste"
      @click="emit('close')"
    >
      <ArrowLeft :size="18" aria-hidden="true" />
    </button>
    <h2 class="min-w-0 flex-1 editorial-heading text-lg wrap-anywhere">
      {{ account.email }}
    </h2>
    <button
      type="button"
      class="grid size-11 shrink-0 cursor-pointer place-items-center hover:text-primary"
      aria-label="Copier l’adresse"
      title="Copier l’adresse"
      @click="copyEmail"
    >
      <Check v-if="copied === 'done'" :size="18" aria-hidden="true" />
      <Copy v-else :size="18" aria-hidden="true" />
    </button>
  </div>
  <p
    role="status"
    :class="
      copied === 'failed'
        ? 'border-b-2 border-primary bg-primary-soft px-[18px] py-2 text-sm font-semibold text-primary'
        : 'sr-only'
    "
  >
    {{
      copied === 'done'
        ? 'Adresse copiée'
        : copied === 'failed'
          ? 'La copie a échoué.'
          : ''
    }}
  </p>

  <section
    class="border-b border-line-hover p-4 text-sm sm:text-[13px] min-[1280px]:px-[18px] min-[100rem]:text-sm"
    aria-label="Étapes de l’inscription"
  >
    <ol>
      <li
        v-for="(step, index) in steps"
        :key="step.label"
        class="relative pb-3.5 pl-[26px] last:pb-0"
        :class="texts[step.tone]"
      >
        <span
          v-if="index < steps.length - 1"
          class="absolute top-[17px] -bottom-1 left-1.5 w-0.5 bg-line-hover"
          aria-hidden="true"
        />
        <span
          class="absolute top-[3px] left-0 size-3.5 border-2"
          :class="markers[step.tone]"
          aria-hidden="true"
        />
        <span class="flex flex-wrap justify-between gap-x-3 max-sm:flex-col">
          <span class="font-bold">{{ step.label }}</span>
          <span v-if="step.date" class="font-mono text-[13px] tabular-nums">{{
            step.date
          }}</span>
          <span v-if="step.name" class="font-semibold wrap-anywhere">{{
            step.name
          }}</span>
        </span>
      </li>
    </ol>
  </section>

  <section
    class="p-4 text-sm sm:text-[13px] min-[1280px]:px-[18px] min-[100rem]:text-sm"
    aria-labelledby="admin-account-access"
  >
    <h3 id="admin-account-access" class="mb-2 font-mono text-xs font-bold">
      Connexion
    </h3>
    <dl>
      <div
        v-for="item in access"
        :key="item.label"
        class="flex flex-wrap justify-between gap-x-3 py-[5px] max-sm:flex-col"
      >
        <dt class="flex items-center gap-2.5 font-bold">
          <Check
            v-if="item.allowed"
            :size="16"
            class="shrink-0 text-accent"
            aria-hidden="true"
          />
          <X
            v-else
            :size="16"
            class="shrink-0 text-primary"
            aria-hidden="true"
          />
          {{ item.label }}
        </dt>
        <dd class="max-sm:pl-[26px] sm:ml-auto sm:text-right">
          {{ item.result }}
        </dd>
      </div>
    </dl>
  </section>
</template>
