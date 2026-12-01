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
  <section class="mx-auto max-w-6xl space-y-6 px-4 py-8 sm:px-6">
    <div class="gba-panel p-6">
      <div class="flex items-center gap-3.5">
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#E7DEC0] shadow-[2px_2px_0_#1E293B]"
        >
          <PixelIcon name="shield" size="lg" />
        </div>
        <div>
          <h1 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B] sm:text-3xl">
            {{ t('admin.title') }}
          </h1>
          <p class="text-sm text-[#475569]">{{ t('admin.subtitle') }}</p>
        </div>
      </div>

      <div
        role="tablist"
        class="mt-6 flex flex-wrap gap-2.5 border-t-2 border-[#E7DEC0] pt-4"
      >
        <button
          data-testid="tab-policy"
          role="tab"
          :aria-selected="activeTab === 'policy'"
          type="button"
          class="gba-tab"
          :class="activeTab === 'policy' ? 'gba-tab-active' : 'gba-tab-inactive'"
          @click="switchAdminTab('policy')"
        >
          <Sliders class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('admin.tabs.policy') }}</span>
        </button>

        <button
          data-testid="tab-users"
          role="tab"
          :aria-selected="activeTab === 'users'"
          type="button"
          class="gba-tab"
          :class="activeTab === 'users' ? 'gba-tab-active' : 'gba-tab-inactive'"
          @click="switchAdminTab('users')"
        >
          <Users class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('admin.tabs.users') }}</span>
        </button>

        <button
          data-testid="tab-categories"
          role="tab"
          :aria-selected="activeTab === 'categories'"
          type="button"
          class="gba-tab"
          :class="activeTab === 'categories' ? 'gba-tab-active' : 'gba-tab-inactive'"
          @click="switchAdminTab('categories')"
        >
          <FolderKanban class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('admin.tabs.categories') }}</span>
        </button>

        <button
          data-testid="tab-audit"
          role="tab"
          :aria-selected="activeTab === 'audit'"
          type="button"
          class="gba-tab"
          :class="activeTab === 'audit' ? 'gba-tab-active' : 'gba-tab-inactive'"
          @click="switchAdminTab('audit')"
        >
          <FileText class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('admin.tabs.audit') }}</span>
        </button>
      </div>
    </div>

    <div
      v-if="adminStore.errorMessage"
      role="alert"
      class="gba-alert-error flex items-start gap-2.5 p-4 text-sm font-medium"
    >
      <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[#DC2626]" :stroke-width="2.25" aria-hidden="true" />
      <span>{{ adminStore.errorMessage }}</span>
    </div>

    <AccessPolicyPanel v-if="activeTab === 'policy'" />
    <UserManagementPanel v-else-if="activeTab === 'users'" />
    <CategoryManagerPanel v-else-if="activeTab === 'categories'" />
    <AuditLogPanel v-else />
  </section>
</template>
