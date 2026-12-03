<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { Badge, Button, Card, Input, Modal } from '@cobham/ui-vue'
import { KeyRound, Plus, Search, ShieldOff, UserCheck, UserX } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { AccountRole, AccountStatus, AdminUserItem } from '@/shared/types/index'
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
  if (newPassword.value.length < 8) return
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
  <div>
    <div class="cb-panel space-y-5 p-5 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-lg font-extrabold text-[var(--cb-text)]">{{ t('admin.users.heading') }}</h2>
        <Button
          data-testid="open-create-user"
          variant="primary"
          class="min-h-10 text-xs"
          @click="showCreateModal = true; playNav()"
        >
          <Plus class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.users.createBtn') }}</span>
        </Button>
      </div>

      <form class="grid gap-3 sm:grid-cols-4" @submit.prevent="reloadUsers">
        <div class="relative sm:col-span-2">
          <Search class="pointer-events-none absolute left-3 top-3 h-4 w-4 text-[var(--cb-muted)]" aria-hidden="true" />
          <Input
            v-model="search"
            data-testid="user-search"
            type="search"
            :placeholder="t('admin.users.searchPlaceholder')"
            class="pl-9"
          />
        </div>

        <select
          v-model="roleFilter"
          data-testid="filter-role"
          :aria-label="t('admin.users.colRole')"
          class="cb-select"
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
          class="cb-select"
        >
          <option value="">{{ t('admin.users.allStatuses') }}</option>
          <option value="active">{{ t('admin.users.status.active') }}</option>
          <option value="pending">{{ t('admin.users.status.pending') }}</option>
          <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
        </select>
      </form>

      <div
        v-if="adminStore.users.length === 0"
        class="cb-panel-recessed p-6 text-center text-sm font-medium text-[var(--cb-muted)]"
      >
        {{ t('admin.users.empty') }}
      </div>

      <template v-else>
        <!-- Mobile Cards (<md) -->
        <div class="space-y-3 md:hidden">
          <Card v-for="user in adminStore.users" :key="`card-${user.id}`" flush>
            <div class="space-y-3 p-4">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <p class="truncate text-sm font-extrabold text-[var(--cb-text)]">{{ user.username }}</p>
                  <p class="truncate text-xs text-[var(--cb-muted)]">{{ user.email }}</p>
                </div>
                <Badge
                  :variant="user.status === 'active' ? 'primary' : user.status === 'pending' ? 'warn' : 'danger'"
                  class="shrink-0"
                >
                  {{ t(`admin.users.status.${user.status}`) }}
                </Badge>
              </div>

              <div class="flex items-center justify-between gap-2">
                <select
                  :value="user.role"
                  :aria-label="`${user.username} ${t('admin.users.colRole')}`"
                  class="cb-select w-auto min-w-32 text-xs"
                  @change="handleRoleChange(user, $event)"
                >
                  <option value="player">{{ t('nav.role.player') }}</option>
                  <option value="creator">{{ t('nav.role.creator') }}</option>
                  <option value="admin">{{ t('nav.role.admin') }}</option>
                </select>
                <span class="cb-mono text-xs text-[var(--cb-muted)]">
                  {{ user.quizzesOwned }} / {{ user.sessionsPlayed }}
                </span>
              </div>

              <div class="flex flex-wrap gap-2">
                <Button
                  v-if="user.status === 'pending'"
                  variant="primary"
                  size="xs"
                  class="min-h-9 px-3 text-xs"
                  @click="handleApprove(user)"
                >
                  {{ t('admin.users.approve') }}
                </Button>
                <Button variant="secondary" size="xs" class="min-h-9 px-3 text-xs" @click="handleToggleStatus(user)">
                  {{ user.status === 'disabled' ? t('admin.users.enable') : t('admin.users.disable') }}
                </Button>
                <Button
                  :data-testid="`mobile-revoke-${user.id}`"
                  variant="ghost"
                  size="xs"
                  class="min-h-9 px-3 text-xs"
                  @click="adminStore.revokeUserSessions(user.id)"
                >
                  <ShieldOff class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.users.revokeSessions') }}</span>
                </Button>
                <Button
                  :data-testid="`mobile-reset-${user.id}`"
                  variant="ghost"
                  size="xs"
                  class="min-h-9 px-3 text-xs"
                  @click="resetTargetId = resetTargetId === user.id ? null : user.id; playNav()"
                >
                  <KeyRound class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.users.resetPassword') }}</span>
                </Button>
              </div>

              <form
                v-if="resetTargetId === user.id"
                class="cb-panel-recessed mt-2 flex flex-wrap items-center gap-2 p-2"
                @submit.prevent="handleResetPassword(user.id)"
              >
                <input
                  v-model="newPassword"
                  type="password"
                  minlength="8"
                  required
                  :placeholder="t('admin.users.resetPrompt')"
                  class="cb-input min-w-0 flex-1 text-xs"
                />
                <Button type="submit" variant="primary" size="xs" class="min-h-9 px-3 text-xs">
                  {{ t('admin.policy.save') }}
                </Button>
              </form>
            </div>
          </Card>
        </div>

        <!-- Desktop Governance Table (>=md) -->
        <div class="cb-scroll hidden max-h-[540px] overflow-auto border-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] md:block">
          <table class="w-full border-collapse text-left text-sm">
            <thead class="sticky top-0 z-10 border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-header)] text-xs uppercase text-[var(--cb-muted)]">
              <tr>
                <th class="px-4 py-3">{{ t('admin.users.colUser') }}</th>
                <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
                <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
                <th class="px-4 py-3">{{ t('admin.users.colActivity') }}</th>
                <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--cb-border-steel)]">
              <tr v-for="user in adminStore.users" :key="user.id">
                <td class="px-4 py-3">
                  <div class="font-bold text-[var(--cb-text)]">{{ user.username }}</div>
                  <div class="text-xs text-[var(--cb-muted)]">{{ user.email }}</div>
                </td>
                <td class="px-4 py-3">
                  <select
                    :value="user.role"
                    :aria-label="`${user.username} ${t('admin.users.colRole')}`"
                    class="cb-select w-auto min-w-32 text-xs font-semibold"
                    @change="handleRoleChange(user, $event)"
                  >
                    <option value="player">{{ t('nav.role.player') }}</option>
                    <option value="creator">{{ t('nav.role.creator') }}</option>
                    <option value="admin">{{ t('nav.role.admin') }}</option>
                  </select>
                </td>
                <td class="px-4 py-3">
                  <Badge
                    :variant="user.status === 'active' ? 'primary' : user.status === 'pending' ? 'warn' : 'danger'"
                  >
                    {{ t(`admin.users.status.${user.status}`) }}
                  </Badge>
                </td>
                <td class="cb-mono px-4 py-3 text-xs font-semibold text-[var(--cb-muted)]">
                  {{ user.quizzesOwned }} / {{ user.sessionsPlayed }}
                </td>
                <td class="px-4 py-3">
                  <div class="flex flex-wrap items-center gap-2">
                    <Button
                      v-if="user.status === 'pending'"
                      variant="primary"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="handleApprove(user)"
                    >
                      <UserCheck class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.users.approve') }}</span>
                    </Button>

                    <Button
                      :data-testid="`toggle-status-${user.id}`"
                      variant="secondary"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="handleToggleStatus(user)"
                    >
                      <UserX class="h-3.5 w-3.5 text-[var(--cb-danger-fg)]" aria-hidden="true" />
                      <span>{{ user.status === 'disabled' ? t('admin.users.enable') : t('admin.users.disable') }}</span>
                    </Button>

                    <Button
                      variant="ghost"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="adminStore.revokeUserSessions(user.id)"
                    >
                      <ShieldOff class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.users.revokeSessions') }}</span>
                    </Button>

                    <Button
                      variant="ghost"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="resetTargetId = resetTargetId === user.id ? null : user.id; playNav()"
                    >
                      <KeyRound class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.users.resetPassword') }}</span>
                    </Button>
                  </div>

                  <form
                    v-if="resetTargetId === user.id"
                    class="cb-panel-recessed mt-2 flex flex-wrap items-center gap-2 p-2"
                    @submit.prevent="handleResetPassword(user.id)"
                  >
                    <input
                      v-model="newPassword"
                      type="password"
                      minlength="8"
                      required
                      :placeholder="t('admin.users.resetPrompt')"
                      class="cb-input min-w-0 flex-1 text-xs"
                    />
                    <Button type="submit" variant="primary" size="xs" class="min-h-9 px-3 text-xs">
                      {{ t('admin.policy.save') }}
                    </Button>
                  </form>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>

    <Modal
      :open="showCreateModal"
      :title="t('admin.users.createTitle')"
      size="sm"
      @update:open="showCreateModal = $event"
    >
      <form data-testid="create-user-form" class="space-y-3.5" @submit.prevent="handleCreateUser">
        <div>
          <label for="create-email" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
            {{ t('auth.emailLabel') }}
          </label>
          <Input
            id="create-email"
            v-model="createForm.email"
            data-testid="create-user-email"
            type="email"
            required
          />
        </div>

        <div>
          <label for="create-username" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
            {{ t('auth.usernameLabel') }}
          </label>
          <Input
            id="create-username"
            v-model="createForm.username"
            data-testid="create-user-username"
            type="text"
            required
          />
        </div>

        <div>
          <label for="create-password" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
            {{ t('auth.passwordLabel') }}
          </label>
          <Input
            id="create-password"
            v-model="createForm.password"
            data-testid="create-user-password"
            type="password"
            minlength="8"
            required
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="create-role" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
              {{ t('admin.users.colRole') }}
            </label>
            <select id="create-role" v-model="createForm.role" class="cb-select">
              <option value="player">{{ t('nav.role.player') }}</option>
              <option value="creator">{{ t('nav.role.creator') }}</option>
              <option value="admin">{{ t('nav.role.admin') }}</option>
            </select>
          </div>
          <div>
            <label for="create-status" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
              {{ t('admin.users.colStatus') }}
            </label>
            <select id="create-status" v-model="createForm.status" class="cb-select">
              <option value="active">{{ t('admin.users.status.active') }}</option>
              <option value="pending">{{ t('admin.users.status.pending') }}</option>
              <option value="disabled">{{ t('admin.users.status.disabled') }}</option>
            </select>
          </div>
        </div>

        <div class="flex justify-end gap-2 border-t-2 border-[var(--cb-border-steel)] pt-4">
          <Button variant="ghost" class="min-h-10 text-xs" @click="showCreateModal = false">
            {{ t('admin.users.cancel') }}
          </Button>
          <Button type="submit" variant="primary" class="min-h-10 px-4 text-xs">
            {{ t('admin.users.submitCreate') }}
          </Button>
        </div>
      </form>
    </Modal>
  </div>
</template>
