<script setup lang="ts">
import { Badge, Card } from '@cobham/ui-vue'
import { useAdminStore } from '@/shared/stores/adminStore'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
</script>

<template>
  <div class="cb-panel space-y-4 p-5 sm:p-6">
    <h2 class="text-lg font-extrabold text-[var(--cb-text)]">{{ t('admin.audit.heading') }}</h2>

    <div
      v-if="adminStore.auditLogs.length === 0"
      class="cb-panel-recessed p-6 text-center text-sm font-medium text-[var(--cb-muted)]"
    >
      {{ t('admin.audit.empty') }}
    </div>

    <template v-else>
      <div class="space-y-2.5 md:hidden">
        <Card v-for="log in adminStore.auditLogs" :key="`mobile-log-${log.id}`" flush>
          <div class="space-y-1.5 p-3">
            <div class="flex items-center justify-between gap-2">
              <Badge variant="info">{{ log.action }}</Badge>
              <span class="cb-mono text-[11px] text-[var(--cb-muted)]">{{ log.createdAt }}</span>
            </div>
            <p class="text-xs font-bold text-[var(--cb-text)]">{{ log.actorUsername || log.actorEmail || '-' }}</p>
            <p class="cb-mono truncate text-[11px] text-[var(--cb-dim)]">{{ log.targetId }}</p>
          </div>
        </Card>
      </div>

      <div class="cb-scroll hidden max-h-[540px] overflow-auto border-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] md:block">
        <table class="w-full border-collapse text-left text-sm">
          <thead class="sticky top-0 z-10 border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-header)] text-xs uppercase text-[var(--cb-muted)]">
            <tr>
              <th class="px-4 py-3">{{ t('admin.audit.colTime') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colActor') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colAction') }}</th>
              <th class="px-4 py-3">{{ t('admin.audit.colTarget') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--cb-border-steel)]">
            <tr v-for="log in adminStore.auditLogs" :key="log.id">
              <td class="cb-mono whitespace-nowrap px-4 py-3 text-xs text-[var(--cb-muted)]">{{ log.createdAt }}</td>
              <td class="px-4 py-3 font-semibold text-[var(--cb-text)]">{{ log.actorUsername || log.actorEmail || '-' }}</td>
              <td class="px-4 py-3">
                <Badge variant="info">{{ log.action }}</Badge>
              </td>
              <td class="cb-mono px-4 py-3 text-xs text-[var(--cb-muted)]">{{ log.targetId }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>
