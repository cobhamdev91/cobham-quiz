<script setup lang="ts">
import { useAdminStore } from '@/shared/stores/adminStore'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
</script>

<template>
  <div class="gba-panel space-y-4 p-6">
    <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('admin.audit.heading') }}</h2>

    <div
      v-if="adminStore.auditLogs.length === 0"
      class="gba-panel-muted p-6 text-center text-sm font-medium text-[#475569]"
    >
      {{ t('admin.audit.empty') }}
    </div>

    <div v-else class="gba-table-wrap">
      <table class="gba-table">
        <thead>
          <tr>
            <th class="px-4 py-3">{{ t('admin.audit.colTime') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colActor') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colAction') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colTarget') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="log in adminStore.auditLogs" :key="log.id">
            <td class="whitespace-nowrap px-4 py-3 font-mono text-xs text-[#475569]">{{ log.createdAt }}</td>
            <td class="px-4 py-3 font-semibold text-[#1E293B]">{{ log.actorUsername || log.actorEmail || '-' }}</td>
            <td class="px-4 py-3">
              <span class="gba-badge gba-badge-cobalt font-mono text-xs">{{ log.action }}</span>
            </td>
            <td class="px-4 py-3 font-mono text-xs text-[#475569]">{{ log.targetId }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
