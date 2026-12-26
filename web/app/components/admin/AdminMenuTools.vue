<script setup lang="ts">
import { adminMenuBadge, type AdminHomeTone } from '~/utils/adminHome'
import { formatCount } from '~/utils/adminTmdbReview'
import { ADMIN_TOOL_GROUPS, ADMIN_TOOLS } from '~/utils/adminTools'

const route = useRoute()
const { rows } = useAdminSummary()

const badgeClasses = {
  failed: 'bg-primary text-white',
  attention: 'bg-amber-200',
  stock: 'text-muted',
} satisfies Record<AdminHomeTone, string>

const groups = computed(() =>
  ADMIN_TOOL_GROUPS.map((name) => ({
    name,
    tools: ADMIN_TOOLS.filter((tool) => tool.group === name).map((tool) => {
      const row = rows.value?.find((item) => item.tool.key === tool.key)
      return {
        ...tool,
        badge: row ? adminMenuBadge(row) : null,
        current: route.path === tool.path,
      }
    }),
  })),
)
</script>

<template>
  <nav class="grid lg:grid-cols-3" aria-label="Outils d’administration">
    <section
      v-for="group in groups"
      :key="group.name"
      class="border-line-hover lg:not-last:border-r"
    >
      <h2
        class="flex h-[30px] items-center border-b-2 border-ink bg-highlight px-4 font-mono text-xs font-bold max-lg:not-first:border-t-2"
      >
        {{ group.name }}
      </h2>
      <ul>
        <li
          v-for="tool in group.tools"
          :key="tool.key"
          class="not-last:border-b not-last:border-line"
        >
          <NuxtLink
            :to="tool.path"
            data-admin-tool
            class="flex h-[50px] items-center justify-between gap-3 px-4 text-[14.5px] font-bold transition-colors hover:bg-accent-soft focus-visible:ring-inset focus-visible:ring-offset-0"
            :class="tool.current ? 'bg-highlight/40 shadow-[inset_4px_0_0_#27272a]' : ''"
            :aria-current="tool.current ? 'page' : undefined"
          >
            {{ tool.menuName }}
            <span
              v-if="tool.badge"
              class="px-1.5 font-mono text-[13px] leading-5 tabular-nums"
              :class="badgeClasses[tool.badge.tone]"
            >
              {{ formatCount(tool.badge.value) }}
              <span class="sr-only">{{ tool.badge.label }}</span>
            </span>
          </NuxtLink>
        </li>
      </ul>
    </section>
  </nav>
</template>
