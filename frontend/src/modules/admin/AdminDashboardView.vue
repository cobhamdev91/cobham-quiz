<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { FileText, FolderKanban, ShieldAlert, Sliders, Users } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import AccessPolicyPanel from './AccessPolicyPanel.vue'
import UserManagementPanel from './UserManagementPanel.vue'
import CategoryManagerPanel from './CategoryManagerPanel.vue'
import AuditLogPanel from './AuditLogPanel.vue'
import { t } from '@/shared/i18n/vi'

type AdminTab = 'policy' | 'users' | 'categories' | 'audit'

const adminStore = useAdminStore()
const { playSelect } = useRetroSfx()
const activeTab = ref<AdminTab>('policy')

function switchAdminTab(tab: AdminTab): void {
  playSelect()
  activeTab.value = tab
}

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
  <section class="space-y-6">
    <div class="cb-dialog p-5 sm:p-6">
      <div class="flex items-center gap-3.5">
        <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-px-amber-border)] bg-[var(--cb-px-amber-bg)]">
          <PixelIcon name="shield" size="lg" />
        </div>
        <div>
          <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-2xl">
            {{ t('admin.title') }}
          </h1>
          <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-px-muted)]">{{ t('admin.subtitle') }}</p>
        </div>
      </div>

      <div
        role="tablist"
        class="mt-5 flex flex-wrap gap-2 border-t-2 border-[var(--cb-px-border-steel)] pt-4"
      >
        <button
          data-testid="tab-policy"
          role="tab"
          :aria-selected="activeTab === 'policy'"
          type="button"
          class="cb-tab flex items-center gap-2 text-xs"
          :class="activeTab === 'policy' ? 'cb-tab-active' : ''"
          @click="switchAdminTab('policy')"
        >
          <Sliders class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.policy') }}</span>
        </button>

        <button
          data-testid="tab-users"
          role="tab"
          :aria-selected="activeTab === 'users'"
          type="button"
          class="cb-tab flex items-center gap-2 text-xs"
          :class="activeTab === 'users' ? 'cb-tab-active' : ''"
          @click="switchAdminTab('users')"
        >
          <Users class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.users') }}</span>
        </button>

        <button
          data-testid="tab-categories"
          role="tab"
          :aria-selected="activeTab === 'categories'"
          type="button"
          class="cb-tab flex items-center gap-2 text-xs"
          :class="activeTab === 'categories' ? 'cb-tab-active' : ''"
          @click="switchAdminTab('categories')"
        >
          <FolderKanban class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.categories') }}</span>
        </button>

        <button
          data-testid="tab-audit"
          role="tab"
          :aria-selected="activeTab === 'audit'"
          type="button"
          class="cb-tab flex items-center gap-2 text-xs"
          :class="activeTab === 'audit' ? 'cb-tab-active' : ''"
          @click="switchAdminTab('audit')"
        >
          <FileText class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.tabs.audit') }}</span>
        </button>
      </div>
    </div>

    <div
      v-if="adminStore.errorMessage"
      role="alert"
      class="cb-alert-error flex items-start gap-2.5 p-4 text-sm font-medium"
    >
      <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-px-crimson)]" aria-hidden="true" />
      <span>{{ adminStore.errorMessage }}</span>
    </div>

    <AccessPolicyPanel v-if="activeTab === 'policy'" />
    <UserManagementPanel v-else-if="activeTab === 'users'" />
    <CategoryManagerPanel v-else-if="activeTab === 'categories'" />
    <AuditLogPanel v-else />
  </section>
</template>
