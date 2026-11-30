<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { FileText, FolderKanban, Shield, ShieldAlert, Sliders, Users } from 'lucide-vue-next'
import { useAdminStore } from '@/shared/stores/adminStore'
import AccessPolicyPanel from './AccessPolicyPanel.vue'
import UserManagementPanel from './UserManagementPanel.vue'
import CategoryManagerPanel from './CategoryManagerPanel.vue'
import AuditLogPanel from './AuditLogPanel.vue'
import { t } from '@/shared/i18n/vi'

type AdminTab = 'policy' | 'users' | 'categories' | 'audit'

const adminStore = useAdminStore()
const activeTab = ref<AdminTab>('policy')

onMounted(async () => {
  await Promise.all([
    adminStore.loadSettings(),
    adminStore.fetchUsers(),
    adminStore.fetchCategories(),
    adminStore.fetchAuditLogs(),
  ])
})
</script>

<template>
  <section class="mx-auto max-w-6xl space-y-6 px-4 py-8 sm:px-6">
    <div class="rounded-2xl border border-slate-200 bg-white p-6">
      <div class="flex items-center gap-3">
        <div class="flex h-11 w-11 items-center justify-center rounded-xl bg-teal-50 text-teal-700">
          <Shield class="h-6 w-6" aria-hidden="true" />
        </div>
        <div>
          <h1 class="text-xl font-bold text-slate-900">{{ t('admin.title') }}</h1>
          <p class="text-sm text-slate-600">{{ t('admin.subtitle') }}</p>
        </div>
      </div>

      <div
        role="tablist"
        class="mt-6 flex flex-wrap gap-2 border-t border-slate-100 pt-4"
      >
        <button
          data-testid="tab-policy"
          role="tab"
          :aria-selected="activeTab === 'policy'"
          type="button"
          class="inline-flex min-h-11 items-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
          :class="activeTab === 'policy' ? 'bg-teal-700 text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
          @click="activeTab = 'policy'"
        >
          <Sliders class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.policy') }}</span>
        </button>

        <button
          data-testid="tab-users"
          role="tab"
          :aria-selected="activeTab === 'users'"
          type="button"
          class="inline-flex min-h-11 items-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
          :class="activeTab === 'users' ? 'bg-teal-700 text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
          @click="activeTab = 'users'"
        >
          <Users class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.users') }}</span>
        </button>

        <button
          data-testid="tab-categories"
          role="tab"
          :aria-selected="activeTab === 'categories'"
          type="button"
          class="inline-flex min-h-11 items-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
          :class="activeTab === 'categories' ? 'bg-teal-700 text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
          @click="activeTab = 'categories'"
        >
          <FolderKanban class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.categories') }}</span>
        </button>

        <button
          data-testid="tab-audit"
          role="tab"
          :aria-selected="activeTab === 'audit'"
          type="button"
          class="inline-flex min-h-11 items-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
          :class="activeTab === 'audit' ? 'bg-teal-700 text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
          @click="activeTab = 'audit'"
        >
          <FileText class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.audit') }}</span>
        </button>
      </div>
    </div>

    <div
      v-if="adminStore.errorMessage"
      role="alert"
      class="flex items-start gap-2.5 rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-800"
    >
      <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-red-600" aria-hidden="true" />
      <span>{{ adminStore.errorMessage }}</span>
    </div>

    <AccessPolicyPanel v-if="activeTab === 'policy'" />
    <UserManagementPanel v-else-if="activeTab === 'users'" />
    <CategoryManagerPanel v-else-if="activeTab === 'categories'" />
    <AuditLogPanel v-else />
  </section>
</template>
