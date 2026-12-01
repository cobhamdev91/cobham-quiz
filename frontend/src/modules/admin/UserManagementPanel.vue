<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { KeyRound, Plus, Search, ShieldOff, UserCheck, UserX, X } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { AccountRole, AccountStatus, AdminUserItem } from '@/shared/types/api'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
const { playSuccess, playError, playNav } = useRetroSfx()

const search = ref('')
const roleFilter = ref('')
const statusFilter = ref('')
const showCreateModal = ref(false)
const resetTargetId = ref<string | null>(null)
const newPassword = ref('')

const createForm = reactive<{
  email: string
  username: string
  password: string
  role: AccountRole
  status: AccountStatus
}>({
  email: '',
  username: '',
  password: '',
  role: 'player',
  status: 'active',
})

async function reloadUsers(): Promise<void> {
  await adminStore.fetchUsers({
    search: search.value,
    role: roleFilter.value,
    status: statusFilter.value,
  })
}

watch([roleFilter, statusFilter], () => {
  void reloadUsers()
})

async function handleCreateUser(): Promise<void> {
  const ok = await adminStore.createUser({
    email: createForm.email.trim(),
    username: createForm.username.trim(),
    password: createForm.password,
    role: createForm.role,
    status: createForm.status,
  })
  if (ok) {
    playSuccess()
    showCreateModal.value = false
    createForm.email = ''
    createForm.username = ''
    createForm.password = ''
    createForm.role = 'player'
    createForm.status = 'active'
  } else {
    playError()
  }
}

async function handleRoleChange(user: AdminUserItem, event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement
  await adminStore.updateUser(user.id, { role: target.value as AccountRole })
}

async function handleToggleStatus(user: AdminUserItem): Promise<void> {
  const nextStatus: AccountStatus = user.status === 'disabled' ? 'active' : 'disabled'
  await adminStore.updateUser(user.id, { status: nextStatus })
}

async function handleApprove(user: AdminUserItem): Promise<void> {
  await adminStore.updateUser(user.id, { status: 'active' })
}

async function handleResetPassword(userId: string): Promise<void> {
  if (newPassword.value.length < 8) {
    return
  }
  const ok = await adminStore.resetUserPassword(userId, newPassword.value)
  if (ok) {
    playSuccess()
    resetTargetId.value = null
    newPassword.value = ''
  } else {
    playError()
  }
}
</script>

<template>
  <div class="gba-panel space-y-5 p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('admin.users.heading') }}</h2>
      <button
        data-testid="open-create-user"
        type="button"
        class="gba-btn gba-btn-primary px-4 py-2"
        @click="showCreateModal = true; playNav()"
      >
        <Plus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('admin.users.createBtn') }}</span>
      </button>
    </div>

    <form class="grid gap-3 sm:grid-cols-4" @submit.prevent="reloadUsers">
      <div class="relative sm:col-span-2">
        <Search class="pointer-events-none absolute left-3 top-3.5 h-4 w-4 text-[#475569]" :stroke-width="2.25" aria-hidden="true" />
        <input
          v-model="search"
          data-testid="user-search"
          type="search"
          :placeholder="t('admin.users.searchPlaceholder')"
          class="gba-input pl-9"
        />
      </div>

      <select
        v-model="roleFilter"
        data-testid="filter-role"
        :aria-label="t('admin.users.colRole')"
        class="gba-select"
      >
        <option value="">{{ t('admin.users.allRoles') }}</option>
        <option value="player">{{ t('nav.role.player') }}</option>
        <option value="creator">{{ t('nav.role.creator') }}</option>
        <option value="admin">{{ t('nav.role.admin') }}</option>
      </select>

      <select
        v-model="statusFilter"
        data-testid="filter-status"
        :aria-label="t('admin.users.colStatus')"
        class="gba-select"
      >
        <option value="">{{ t('admin.users.allStatuses') }}</option>
        <option value="active">{{ t('admin.users.status.active') }}</option>
        <option value="pending">{{ t('admin.users.status.pending') }}</option>
        <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
      </select>
    </form>

    <div v-if="adminStore.users.length === 0" class="gba-panel-muted p-6 text-center text-sm font-medium text-[#475569]">
      {{ t('admin.users.empty') }}
    </div>

    <div v-else class="gba-table-wrap">
      <table class="gba-table">
        <thead>
          <tr>
            <th class="px-4 py-3">{{ t('admin.users.colUser') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActivity') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="user in adminStore.users" :key="user.id">
            <td class="px-4 py-3">
              <div class="font-bold text-[#1E293B]">{{ user.username }}</div>
              <div class="text-xs text-[#475569]">{{ user.email }}</div>
            </td>
            <td class="px-4 py-3">
              <select
                :value="user.role"
                :aria-label="`${user.username} ${t('admin.users.colRole')}`"
                class="gba-select w-auto min-w-32 text-xs font-semibold"
                @change="handleRoleChange(user, $event)"
              >
                <option value="player">{{ t('nav.role.player') }}</option>
                <option value="creator">{{ t('nav.role.creator') }}</option>
                <option value="admin">{{ t('nav.role.admin') }}</option>
              </select>
            </td>
            <td class="px-4 py-3">
              <span
                class="gba-badge"
                :class="{
                  'gba-badge-emerald': user.status === 'active',
                  'gba-badge-gold': user.status === 'pending',
                  'gba-badge-crimson': user.status === 'disabled',
                }"
              >
                {{ t(`admin.users.status.${user.status}`) }}
              </span>
            </td>
            <td class="px-4 py-3 font-mono text-xs font-semibold text-[#475569]">
              {{ user.quizzesOwned }} / {{ user.sessionsPlayed }}
            </td>
            <td class="px-4 py-3">
              <div class="flex flex-wrap items-center gap-2">
                <button
                  v-if="user.status === 'pending'"
                  type="button"
                  class="gba-btn gba-btn-emerald gba-btn-compact px-3 py-1.5"
                  @click="handleApprove(user)"
                >
                  <UserCheck class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('admin.users.approve') }}</span>
                </button>

                <button
                  :data-testid="`toggle-status-${user.id}`"
                  type="button"
                  class="gba-btn gba-btn-secondary gba-btn-compact px-3 py-1.5"
                  @click="handleToggleStatus(user)"
                >
                  <UserX class="h-4 w-4 text-[#DC2626]" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ user.status === 'disabled' ? t('admin.users.enable') : t('admin.users.disable') }}</span>
                </button>

                <button
                  type="button"
                  class="gba-btn gba-btn-ghost gba-btn-compact px-3 py-1.5"
                  @click="adminStore.revokeUserSessions(user.id)"
                >
                  <ShieldOff class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('admin.users.revokeSessions') }}</span>
                </button>

                <button
                  type="button"
                  class="gba-btn gba-btn-ghost gba-btn-compact px-3 py-1.5"
                  @click="resetTargetId = resetTargetId === user.id ? null : user.id; playNav()"
                >
                  <KeyRound class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('admin.users.resetPassword') }}</span>
                </button>
              </div>

              <form
                v-if="resetTargetId === user.id"
                class="gba-panel-muted mt-2 flex flex-wrap items-center gap-2 p-2"
                @submit.prevent="handleResetPassword(user.id)"
              >
                <input
                  v-model="newPassword"
                  type="password"
                  minlength="8"
                  required
                  :placeholder="t('admin.users.resetPrompt')"
                  class="gba-input min-w-0 flex-1 text-xs"
                />
                <button
                  type="submit"
                  class="gba-btn gba-btn-primary gba-btn-compact px-3 py-1.5"
                >
                  {{ t('admin.policy.save') }}
                </button>
              </form>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-if="showCreateModal"
      role="dialog"
      aria-modal="true"
      data-testid="create-user-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-[#1E293B]/65 p-4"
    >
      <div class="gba-dialog w-full max-w-md overflow-hidden">
        <div class="flex items-center justify-between border-b-[3px] border-[#1E293B] bg-[#E7DEC0] px-6 py-4">
          <div class="flex items-center gap-2.5">
            <PixelIcon name="shield" size="md" />
            <h3 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('admin.users.createTitle') }}</h3>
          </div>
          <button
            type="button"
            :aria-label="t('admin.common.dismiss')"
            class="gba-btn gba-btn-ghost min-w-11 px-0"
            @click="showCreateModal = false"
          >
            <X class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          </button>
        </div>

        <form data-testid="create-user-form" class="space-y-3.5 p-6" @submit.prevent="handleCreateUser">
          <div>
            <label for="create-email" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('auth.emailLabel') }}
            </label>
            <input
              id="create-email"
              v-model="createForm.email"
              data-testid="create-user-email"
              type="email"
              required
              class="gba-input"
            />
          </div>

          <div>
            <label for="create-username" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('auth.usernameLabel') }}
            </label>
            <input
              id="create-username"
              v-model="createForm.username"
              data-testid="create-user-username"
              type="text"
              required
              class="gba-input"
            />
          </div>

          <div>
            <label for="create-password" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('auth.passwordLabel') }}
            </label>
            <input
              id="create-password"
              v-model="createForm.password"
              data-testid="create-user-password"
              type="password"
              minlength="8"
              required
              class="gba-input"
            />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label for="create-role" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('admin.users.colRole') }}
              </label>
              <select
                id="create-role"
                v-model="createForm.role"
                class="gba-select"
              >
                <option value="player">{{ t('nav.role.player') }}</option>
                <option value="creator">{{ t('nav.role.creator') }}</option>
                <option value="admin">{{ t('nav.role.admin') }}</option>
              </select>
            </div>
            <div>
              <label for="create-status" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('admin.users.colStatus') }}
              </label>
              <select
                id="create-status"
                v-model="createForm.status"
                class="gba-select"
              >
                <option value="active">{{ t('admin.users.status.active') }}</option>
                <option value="pending">{{ t('admin.users.status.pending') }}</option>
                <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
              </select>
            </div>
          </div>

          <div class="flex justify-end gap-2 border-t-2 border-[#E7DEC0] pt-4">
            <button
              type="button"
              class="gba-btn gba-btn-secondary gba-btn-compact px-4 py-2"
              @click="showCreateModal = false"
            >
              {{ t('admin.users.cancel') }}
            </button>
            <button
              type="submit"
              class="gba-btn gba-btn-primary px-4 py-2"
            >
              {{ t('admin.users.submitCreate') }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
