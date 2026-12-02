<script setup lang="ts">
import { reactive, watch } from 'vue'
import { CheckCircle2, Save } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import type { AccessPolicy } from '@/shared/types/index'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
const systemStore = useSystemStore()
const { playSuccess, playError } = useRetroSfx()

const draft = reactive<AccessPolicy>({
  registrationMode: adminStore.policy.registrationMode,
  defaultRegisteredRole: adminStore.policy.defaultRegisteredRole,
  allowGuestJoin: adminStore.policy.allowGuestJoin,
  allowAnonymousSolo: adminStore.policy.allowAnonymousSolo,
  allowWanRooms: adminStore.policy.allowWanRooms,
  roleCapabilities: {
    player: { ...adminStore.policy.roleCapabilities.player },
    creator: { ...adminStore.policy.roleCapabilities.creator },
  },
})

watch(
  () => adminStore.policy,
  (next) => {
    draft.registrationMode = next.registrationMode
    draft.defaultRegisteredRole = next.defaultRegisteredRole
    draft.allowGuestJoin = next.allowGuestJoin
    draft.allowAnonymousSolo = next.allowAnonymousSolo
    draft.allowWanRooms = next.allowWanRooms
    draft.roleCapabilities.player = { ...next.roleCapabilities.player }
    draft.roleCapabilities.creator = { ...next.roleCapabilities.creator }
  },
  { deep: true },
)

async function handleSave(): Promise<void> {
  const ok = await adminStore.savePolicy({
    registrationMode: draft.registrationMode,
    defaultRegisteredRole: draft.defaultRegisteredRole,
    allowGuestJoin: draft.allowGuestJoin,
    allowAnonymousSolo: draft.allowAnonymousSolo,
    allowWanRooms: draft.allowWanRooms,
    roleCapabilities: {
      player: { ...draft.roleCapabilities.player },
      creator: { ...draft.roleCapabilities.creator },
    },
  })
  if (ok) playSuccess()
  else playError()
}
</script>

<template>
  <form data-testid="access-policy-form" class="cb-panel space-y-6 p-5 sm:p-6" @submit.prevent="handleSave">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="text-lg font-extrabold text-[var(--cb-px-text)]">{{ t('admin.policy.heading') }}</h2>
      <div
        v-if="adminStore.successMessage"
        role="status"
        class="cb-alert-success inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-bold"
      >
        <CheckCircle2 class="h-4 w-4 text-[var(--cb-px-emerald)]" aria-hidden="true" />
        <span>{{ adminStore.successMessage }}</span>
      </div>
    </div>

    <fieldset class="cb-panel-muted space-y-3 p-4">
      <legend class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
        {{ t('admin.policy.registrationMode') }}
      </legend>
      <div class="grid gap-3 sm:grid-cols-3">
        <label class="cb-card flex min-h-11 cursor-pointer items-center gap-2.5 p-3 text-sm font-semibold">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="open"
            class="h-4 w-4 accent-[var(--cb-px-cyan)]"
          />
          <span>{{ t('admin.policy.modeOpen') }}</span>
        </label>
        <label class="cb-card flex min-h-11 cursor-pointer items-center gap-2.5 p-3 text-sm font-semibold">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="approval"
            class="h-4 w-4 accent-[var(--cb-px-cyan)]"
          />
          <span>{{ t('admin.policy.modeApproval') }}</span>
        </label>
        <label class="cb-card flex min-h-11 cursor-pointer items-center gap-2.5 p-3 text-sm font-semibold">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="closed"
            class="h-4 w-4 accent-[var(--cb-px-cyan)]"
          />
          <span>{{ t('admin.policy.modeClosed') }}</span>
        </label>
      </div>
    </fieldset>

    <div class="grid gap-4 sm:grid-cols-3">
      <div>
        <label for="policy-default-role" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-muted)]">
          {{ t('admin.policy.defaultRole') }}
        </label>
        <select id="policy-default-role" v-model="draft.defaultRegisteredRole" name="defaultRegisteredRole" class="cb-select">
          <option value="player">{{ t('nav.role.player') }}</option>
          <option value="creator">{{ t('nav.role.creator') }}</option>
        </select>
      </div>

      <label class="cb-card flex min-h-11 cursor-pointer items-center gap-3 px-3.5 py-2.5 text-sm font-semibold sm:mt-6">
        <input v-model="draft.allowGuestJoin" name="allowGuestJoin" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
        <span>{{ t('admin.policy.allowGuestJoin') }}</span>
      </label>

      <label class="cb-card flex min-h-11 cursor-pointer items-center gap-3 px-3.5 py-2.5 text-sm font-semibold sm:mt-6">
        <input
          v-model="draft.allowAnonymousSolo"
          name="allowAnonymousSolo"
          type="checkbox"
          class="h-4 w-4 accent-[var(--cb-px-cyan)]"
        />
        <span>{{ t('admin.policy.allowAnonymousSolo') }}</span>
      </label>
    </div>

    <div class="space-y-1.5">
      <label class="cb-card flex min-h-11 cursor-pointer items-center gap-3 px-3.5 py-2.5 text-sm font-semibold">
        <input v-model="draft.allowWanRooms" name="allowWanRooms" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
        <span>{{ t('admin.policy.allowWanRooms') }}</span>
      </label>
      <p
        v-if="systemStore.networkInfo && !systemStore.networkInfo.wanEnabled"
        class="text-xs font-medium text-[var(--cb-px-amber)]"
      >
        {{ t('admin.policy.allowWanHintUnconfigured') }}
      </p>
    </div>

    <div class="space-y-3">
      <h3 class="text-sm font-extrabold text-[var(--cb-px-cyan)]">{{ t('admin.policy.capabilitiesTitle') }}</h3>
      <div class="overflow-x-auto border-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-deep)]">
        <table class="w-full border-collapse text-left text-sm">
          <thead class="border-b-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-header)] text-xs uppercase text-[var(--cb-px-muted)]">
            <tr>
              <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capCreateQuiz') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capHostRoom') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capPlaySolo') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--cb-px-border-steel)]">
            <tr>
              <td class="px-4 py-3 font-bold text-[var(--cb-px-text)]">{{ t('nav.role.player') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canCreateQuiz"
                  name="playerCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canHostRoom"
                  name="playerCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canPlayPublicSolo"
                  name="playerCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
            </tr>
            <tr>
              <td class="px-4 py-3 font-bold text-[var(--cb-px-text)]">{{ t('nav.role.creator') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canCreateQuiz"
                  name="creatorCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canHostRoom"
                  name="creatorCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canPlayPublicSolo"
                  name="creatorCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="flex justify-end border-t-2 border-[var(--cb-px-border-steel)] pt-4">
      <button type="submit" :disabled="adminStore.savingPolicy" class="cb-btn cb-btn-primary min-h-11 px-5 text-xs">
        <Save class="h-4 w-4" aria-hidden="true" />
        <span>{{ adminStore.savingPolicy ? t('admin.policy.saving') : t('admin.policy.save') }}</span>
      </button>
    </div>
  </form>
</template>
