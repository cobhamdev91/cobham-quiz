<script setup lang="ts">
import { useAdminStore } from '@/shared/stores/adminStore'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
</script>

<template>
  <div class="cb-panel space-y-4 p-5 sm:p-6">
    <h2 class="text-lg font-extrabold text-[var(--cb-px-text)]">{{ t('admin.audit.heading') }}</h2>

    <div
      v-if="adminStore.auditLogs.length === 0"
      class="cb-panel-muted p-6 text-center text-sm font-medium text-[var(--cb-px-muted)]"
    >
      {{ t('admin.audit.empty') }}
    </div>

    <template v-else>
      <div class="space-y-2.5 md:hidden">
        <article v-for="log in adminStore.auditLogs" :key="`mobile-log-${log.id}`" class="cb-card space-y-1.5 p-3">
          <div class="flex items-center justify-between gap-2">
            <span class="cb-badge cb-badge-cyan">{{ log.action }}</span>
            <span class="cb-hud text-[11px] text-[var(--cb-px-muted)]">{{ log.createdAt }}</span>
          </div>
          <p class="text-xs font-bold text-[var(--cb-px-text)]">{{ log.actorUsername || log.actorEmail || '-' }}</p>
          <p class="cb-hud truncate text-[11px] text-[var(--cb-px-dim)]">{{ log.targetId }}</p>
        </article>
      </div>

      <div class="hidden max-h-[540px] overflow-auto border-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-deep)] md:block">
        <table class="w-full border-collapse text-left text-sm">
          <thead class="sticky top-0 z-10 border-b-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-header)] text-xs uppercase text-[var(--cb-px-muted)]">
            <tr>
              <th class="px-4 py-3">{{ t('admin.audit.colTime') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colActor') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colAction') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colTarget') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--cb-px-border-steel)]">
            <tr v-for="log in adminStore.auditLogs" :key="log.id">
              <td class="cb-hud whitespace-nowrap px-4 py-3 text-xs text-[var(--cb-px-muted)]">{{ log.createdAt }}</td>
              <td class="px-4 py-3 font-semibold text-[var(--cb-px-text)]">{{ log.actorUsername || log.actorEmail || '-' }}</td>
              <td class="px-4 py-3">
                <span class="cb-badge cb-badge-cyan">{{ log.action }}</span>
              </td>
              <td class="cb-hud px-4 py-3 text-xs text-[var(--cb-px-muted)]">{{ log.targetId }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>
