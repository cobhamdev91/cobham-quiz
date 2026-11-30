<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { KeyRound, Plus, Search, ShieldOff, UserCheck, UserX, X } from 'lucide-vue-next'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { AccountRole, AccountStatus, AdminUserItem } from '@/shared/types/api'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()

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
    showCreateModal.value = false
    createForm.email = ''
    createForm.username = ''
    createForm.password = ''
    createForm.role = 'player'
    createForm.status = 'active'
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
    resetTargetId.value = null
    newPassword.value = ''
  }
}
</script>

<template>
  <div class="space-y-5 rounded-2xl border border-slate-200 bg-white p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="text-lg font-bold text-slate-900">{{ t('admin.users.heading') }}</h2>
      <button
        data-testid="open-create-user"
        type="button"
        class="inline-flex min-h-11 items-center gap-2 rounded-xl bg-teal-700 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-teal-800"
        @click="showCreateModal = true"
      >
        <Plus class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('admin.users.createBtn') }}</span>
      </button>
    </div>

    <form class="grid gap-3 sm:grid-cols-4" @submit.prevent="reloadUsers">
      <div class="relative sm:col-span-2">
        <Search class="pointer-events-none absolute left-3 top-3.5 h-4 w-4 text-slate-400" aria-hidden="true" />
        <input
          v-model="search"
          data-testid="user-search"
          type="search"
          :placeholder="t('admin.users.searchPlaceholder')"
          class="min-h-11 w-full rounded-xl border border-slate-300 bg-white pl-9 pr-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
        />
      </div>

      <select
        v-model="roleFilter"
        data-testid="filter-role"
        :aria-label="t('admin.users.colRole')"
        class="min-h-11 rounded-xl border border-slate-300 bg-white px-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none"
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
        class="min-h-11 rounded-xl border border-slate-300 bg-white px-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none"
      >
        <option value="">{{ t('admin.users.allStatuses') }}</option>
        <option value="active">{{ t('admin.users.status.active') }}</option>
        <option value="pending">{{ t('admin.users.status.pending') }}</option>
        <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
      </select>
    </form>

    <div v-if="adminStore.users.length === 0" class="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-600">
      {{ t('admin.users.empty') }}
    </div>

    <div v-else class="overflow-x-auto rounded-xl border border-slate-200">
      <table class="w-full text-left text-sm">
        <thead class="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
          <tr>
            <th class="px-4 py-3">{{ t('admin.users.colUser') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActivity') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="user in adminStore.users" :key="user.id">
            <td class="px-4 py-3">
              <div class="font-semibold text-slate-900">{{ user.username }}</div>
              <div class="text-xs text-slate-500">{{ user.email }}</div>
            </td>
            <td class="px-4 py-3">
              <select
                :value="user.role"
                :aria-label="`${user.username} ${t('admin.users.colRole')}`"
                class="min-h-9 rounded-lg border border-slate-300 bg-white px-2.5 text-xs font-medium text-slate-800"
                @change="handleRoleChange(user, $event)"
              >
                <option value="player">{{ t('nav.role.player') }}</option>
                <option value="creator">{{ t('nav.role.creator') }}</option>
                <option value="admin">{{ t('nav.role.admin') }}</option>
              </select>
            </td>
            <td class="px-4 py-3">
              <span
                class="inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold"
                :class="{
                  'bg-emerald-50 text-emerald-800': user.status === 'active',
                  'bg-amber-50 text-amber-800': user.status === 'pending',
                  'bg-red-50 text-red-800': user.status === 'disabled',
                }"
              >
                {{ t(`admin.users.status.${user.status}`) }}
              </span>
            </td>
            <td class="px-4 py-3 text-xs text-slate-600">
              {{ user.quizzesOwned }} / {{ user.sessionsPlayed }}
            </td>
            <td class="px-4 py-3">
              <div class="flex flex-wrap items-center gap-2">
                <button
                  v-if="user.status === 'pending'"
                  type="button"
                  class="inline-flex min-h-9 items-center gap-1 rounded-lg bg-emerald-600 px-2.5 py-1 text-xs font-semibold text-white hover:bg-emerald-700"
                  @click="handleApprove(user)"
                >
                  <UserCheck class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.users.approve') }}</span>
                </button>

                <button
                  :data-testid="`toggle-status-${user.id}`"
                  type="button"
                  class="inline-flex min-h-9 items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-800 hover:bg-slate-50"
                  @click="handleToggleStatus(user)"
                >
                  <UserX class="h-3.5 w-3.5 text-red-600" aria-hidden="true" />
                  <span>{{ user.status === 'disabled' ? t('admin.users.enable') : t('admin.users.disable') }}</span>
                </button>

                <button
                  type="button"
                  class="inline-flex min-h-9 items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                  @click="adminStore.revokeUserSessions(user.id)"
                >
                  <ShieldOff class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.users.revokeSessions') }}</span>
                </button>

                <button
                  type="button"
                  class="inline-flex min-h-9 items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                  @click="resetTargetId = user.id"
                >
                  <KeyRound class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.users.resetPassword') }}</span>
                </button>
              </div>

              <form
                v-if="resetTargetId === user.id"
                class="mt-2 flex items-center gap-2"
                @submit.prevent="handleResetPassword(user.id)"
              >
                <input
                  v-model="newPassword"
                  type="password"
                  minlength="8"
                  required
                  :placeholder="t('admin.users.resetPrompt')"
                  class="min-h-9 rounded-lg border border-slate-300 px-2.5 text-xs"
                />
                <button
                  type="submit"
                  class="min-h-9 rounded-lg bg-teal-700 px-3 text-xs font-semibold text-white"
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
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4"
    >
      <div class="w-full max-w-md rounded-2xl bg-white p-6 shadow-xl">
        <div class="mb-4 flex items-center justify-between">
          <h3 class="text-lg font-bold text-slate-900">{{ t('admin.users.createTitle') }}</h3>
          <button
            type="button"
            :aria-label="t('admin.common.dismiss')"
            class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100"
            @click="showCreateModal = false"
          >
            <X class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        <form data-testid="create-user-form" class="space-y-3.5" @submit.prevent="handleCreateUser">
          <div>
            <label for="create-email" class="mb-1 block text-xs font-semibold text-slate-700">
              {{ t('auth.emailLabel') }}
            </label>
            <input
              id="create-email"
              v-model="createForm.email"
              data-testid="create-user-email"
              type="email"
              required
              class="min-h-11 w-full rounded-xl border border-slate-300 px-3 text-sm"
            />
          </div>

          <div>
            <label for="create-username" class="mb-1 block text-xs font-semibold text-slate-700">
              {{ t('auth.usernameLabel') }}
            </label>
            <input
              id="create-username"
              v-model="createForm.username"
              data-testid="create-user-username"
              type="text"
              required
              class="min-h-11 w-full rounded-xl border border-slate-300 px-3 text-sm"
            />
          </div>

          <div>
            <label for="create-password" class="mb-1 block text-xs font-semibold text-slate-700">
              {{ t('auth.passwordLabel') }}
            </label>
            <input
              id="create-password"
              v-model="createForm.password"
              data-testid="create-user-password"
              type="password"
              minlength="8"
              required
              class="min-h-11 w-full rounded-xl border border-slate-300 px-3 text-sm"
            />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label for="create-role" class="mb-1 block text-xs font-semibold text-slate-700">
                {{ t('admin.users.colRole') }}
              </label>
              <select
                id="create-role"
                v-model="createForm.role"
                class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3 text-sm"
              >
                <option value="player">{{ t('nav.role.player') }}</option>
                <option value="creator">{{ t('nav.role.creator') }}</option>
                <option value="admin">{{ t('nav.role.admin') }}</option>
              </select>
            </div>
            <div>
              <label for="create-status" class="mb-1 block text-xs font-semibold text-slate-700">
                {{ t('admin.users.colStatus') }}
              </label>
              <select
                id="create-status"
                v-model="createForm.status"
                class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3 text-sm"
              >
                <option value="active">{{ t('admin.users.status.active') }}</option>
                <option value="pending">{{ t('admin.users.status.pending') }}</option>
                <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
              </select>
            </div>
          </div>

          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="min-h-11 rounded-xl border border-slate-300 px-4 text-sm font-medium text-slate-700"
              @click="showCreateModal = false"
            >
              {{ t('admin.users.cancel') }}
            </button>
            <button
              type="submit"
              class="min-h-11 rounded-xl bg-teal-700 px-4 text-sm font-semibold text-white hover:bg-teal-800"
            >
              {{ t('admin.users.submitCreate') }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>

