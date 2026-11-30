<script setup lang="ts">
import { useAdminStore } from '@/shared/stores/adminStore'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
</script>

<template>
  <div class="space-y-4 rounded-2xl border border-slate-200 bg-white p-6">
    <h2 class="text-lg font-bold text-slate-900">{{ t('admin.audit.heading') }}</h2>

    <div
      v-if="adminStore.auditLogs.length === 0"
      class="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-600"
    >
      {{ t('admin.audit.empty') }}
    </div>

    <div v-else class="overflow-x-auto rounded-xl border border-slate-200">
      <table class="w-full text-left text-sm">
        <thead class="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
          <tr>
            <th class="px-4 py-3">{{ t('admin.audit.colTime') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colActor') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colAction') }}</th>
            <th class="px-4 py-3">{{ t('admin.audit.colTarget') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="log in adminStore.auditLogs" :key="log.id">
            <td class="whitespace-nowrap px-4 py-3 font-mono text-xs text-slate-600">{{ log.createdAt }}</td>
            <td class="px-4 py-3 text-slate-800">{{ log.actorUsername || log.actorEmail || '-' }}</td>
            <td class="px-4 py-3 font-mono text-xs font-semibold text-teal-800">{{ log.action }}</td>
            <td class="px-4 py-3 font-mono text-xs text-slate-600">{{ log.targetId }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

