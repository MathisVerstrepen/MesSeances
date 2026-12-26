<script setup lang="ts">
import type { AdminAccountItem } from '~/types/api'
import {
  adminAccountStateLabels,
  formatAdminAccountDate,
  formatAdminAccountShortDate,
  splitAdminAccountMatch,
  type AdminAccountSort,
  type AdminAccountSortKey,
} from '~/utils/adminAccounts'

const props = defineProps<{
  accounts: readonly AdminAccountItem[]
  current: AdminAccountItem | null
  query: string
  sort: AdminAccountSort
  /** The search found nothing: these accounts only look like it. */
  near: boolean
  now: number
}>()
const emit = defineEmits<{
  open: [account: AdminAccountItem]
  sort: [key: AdminAccountSortKey]
}>()

const columns = computed<
  readonly { key: AdminAccountSortKey; label: string; wide?: boolean }[]
>(() => [
  { key: 'email', label: props.near ? 'Adresse proche' : 'E-mail' },
  { key: 'username', label: 'Pseudo' },
  { key: 'created', label: 'Inscription' },
  { key: 'verified', label: 'E-mail vérifié', wide: true },
  { key: 'state', label: 'État' },
  { key: 'method', label: 'Connexion' },
])
</script>

<template>
  <div
    role="grid"
    :aria-label="near ? 'Adresses proches' : 'Comptes'"
    class="[--account-cols:minmax(0,1.7fr)_minmax(0,1fr)_166px_172px_200px] @min-[1100px]/accounts:[--account-cols:minmax(0,1.6fr)_minmax(0,1fr)_176px_176px_190px_216px]"
  >
    <div
      role="row"
      class="sticky top-0 z-2 hidden h-[34px] grid-cols-(--account-cols) border-b-2 border-ink bg-highlight font-mono text-xs font-bold whitespace-nowrap @min-[900px]/accounts:grid"
    >
      <div
        v-for="column in columns"
        :key="column.key"
        role="columnheader"
        class="min-w-0"
        :class="{ 'hidden @min-[1100px]/accounts:block': column.wide }"
        :aria-sort="
          sort.key !== column.key
            ? 'none'
            : sort.descending
              ? 'descending'
              : 'ascending'
        "
      >
        <button
          type="button"
          class="h-full w-full cursor-pointer truncate px-2.5 text-left underline-offset-4 hover:underline focus-visible:ring-inset focus-visible:ring-offset-0 @min-[1100px]/accounts:px-3.5"
          @click="emit('sort', column.key)"
        >
          {{ column.label }}
          <span v-if="sort.key === column.key" aria-hidden="true">{{
            sort.descending ? '↓' : '↑'
          }}</span>
        </button>
      </div>
    </div>

    <div
      v-for="account in accounts"
      :key="account.email"
      v-memo="[account, account === current, query, now]"
      role="row"
      :data-account-row="account === current ? 'current' : ''"
      :aria-selected="account === current"
      :tabindex="account === current ? 0 : -1"
      class="grid h-16 scroll-mt-9 cursor-pointer grid-cols-[minmax(0,1fr)_auto] content-center items-center gap-x-3 gap-y-[3px] border-b border-line px-4 text-sm whitespace-nowrap last:border-b-0 focus-visible:ring-inset focus-visible:ring-offset-0 @min-[900px]/accounts:h-8 @min-[900px]/accounts:grid-cols-(--account-cols) @min-[900px]/accounts:gap-0 @min-[900px]/accounts:px-0 @min-[900px]/accounts:*:px-2.5 @min-[1100px]/accounts:*:px-3.5"
      :class="
        account === current
          ? 'bg-highlight/40 shadow-[inset_4px_0_0_var(--color-ink)]'
          : 'hover:bg-accent-soft'
      "
      @click="emit('open', account)"
      @keydown.enter.prevent="emit('open', account)"
    >
      <span
        role="gridcell"
        class="col-span-2 truncate font-bold @min-[900px]/accounts:col-span-1"
        :title="account.email"
        ><template
          v-for="(part, index) in splitAdminAccountMatch(account.email, query)"
          :key="index"
          ><mark v-if="part && index === 1" class="bg-amber-200 text-ink">{{
            part
          }}</mark><template v-else>{{ part }}</template></template
        ></span
      >
      <span
        role="gridcell"
        class="truncate text-xs text-muted @min-[900px]/accounts:text-sm @min-[900px]/accounts:text-ink"
        ><span
          v-if="!account.username"
          class="text-muted @max-[900px]/accounts:hidden"
          >Non choisi</span
        ><template v-else
          ><template
            v-for="(part, index) in splitAdminAccountMatch(account.username, query)"
            :key="index"
            ><mark v-if="part && index === 1" class="bg-amber-200 text-ink">{{
              part
            }}</mark><template v-else>{{ part }}</template></template
          ></template
        ><span class="@min-[900px]/accounts:hidden"
          >{{ account.username ? ' · ' : '' }}
          {{ formatAdminAccountShortDate(account.created_at, now) }}</span
        ></span
      >
      <span
        role="gridcell"
        class="hidden font-mono text-[13px] tabular-nums @min-[900px]/accounts:block"
        ><time :datetime="account.created_at">{{
          formatAdminAccountDate(account.created_at)
        }}</time></span
      >
      <span
        role="gridcell"
        class="hidden font-mono text-[13px] tabular-nums @min-[1100px]/accounts:block"
        ><time
          v-if="account.email_verified_at"
          :datetime="account.email_verified_at"
          >{{
            formatAdminAccountDate(account.email_verified_at)
          }}</time
        ><span v-else class="text-muted">Non vérifié</span></span
      >
      <span role="gridcell" class="text-xs @min-[900px]/accounts:text-[13px]"
        ><span
          :class="{
            'text-muted': account.state === 'complete',
            'inline-block px-1.5 py-px font-bold': account.state !== 'complete',
            'bg-primary-soft text-primary inset-ring inset-ring-primary':
              account.state === 'expired',
            'bg-amber-200':
              account.state === 'pending_email' ||
              account.state === 'pending_username',
          }"
          >{{
            adminAccountStateLabels[account.state]
          }}</span
        ></span
      >
      <span
        role="gridcell"
        class="hidden grid-cols-[112px_1fr] text-[13px] @min-[900px]/accounts:grid @min-[1100px]/accounts:grid-cols-[128px_1fr]"
        ><span
          v-if="!account.has_password && !account.google_linked"
          class="text-muted"
          >Aucune</span
        ><span v-if="account.has_password">Mot de passe</span
        ><span v-if="account.google_linked" class="col-start-2"
          >Google</span
        ></span
      >
    </div>
  </div>
</template>
