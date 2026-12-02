<script setup lang="ts">
import { reactive, watch } from 'vue'
import { CheckCircle2, Save } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import type { AccessPolicy } from '@/shared/types/api'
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
  if (ok) {
    playSuccess()
  } else {
    playError()
  }
}
</script>

<template>
  <form
    data-testid="access-policy-form"
    class="gba-panel space-y-6 p-6"
    @submit.prevent="handleSave"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('admin.policy.heading') }}</h2>
      <div
        v-if="adminStore.successMessage"
        role="status"
        class="gba-alert-success inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-bold"
      >
        <CheckCircle2 class="h-4 w-4 text-[#15803D]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ adminStore.successMessage }}</span>
      </div>
    </div>

    <fieldset class="gba-panel-muted space-y-3 p-4">
      <legend class="font-pixel text-base font-bold text-[#1E293B]">{{ t('admin.policy.registrationMode') }}</legend>
      <div class="grid gap-3 sm:grid-cols-3">
        <label class="flex min-h-11 cursor-pointer items-center gap-2.5 border-2 border-[#1E293B] bg-[#FFFDF5] p-3 text-sm font-medium text-[#1E293B] hover:bg-[#FEF9E7]">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="open"
            class="h-5 w-5 accent-[#2563EB]"
          />
          <span>{{ t('admin.policy.modeOpen') }}</span>
        </label>
        <label class="flex min-h-11 cursor-pointer items-center gap-2.5 border-2 border-[#1E293B] bg-[#FFFDF5] p-3 text-sm font-medium text-[#1E293B] hover:bg-[#FEF9E7]">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="approval"
            class="h-5 w-5 accent-[#2563EB]"
          />
          <span>{{ t('admin.policy.modeApproval') }}</span>
        </label>
        <label class="flex min-h-11 cursor-pointer items-center gap-2.5 border-2 border-[#1E293B] bg-[#FFFDF5] p-3 text-sm font-medium text-[#1E293B] hover:bg-[#FEF9E7]">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="closed"
            class="h-5 w-5 accent-[#2563EB]"
          />
          <span>{{ t('admin.policy.modeClosed') }}</span>
        </label>
      </div>
    </fieldset>

    <div class="grid gap-4 sm:grid-cols-3">
      <div>
        <label for="policy-default-role" class="mb-1.5 block text-sm font-bold text-[#1E293B]">
          {{ t('admin.policy.defaultRole') }}
        </label>
        <select
          id="policy-default-role"
          v-model="draft.defaultRegisteredRole"
          name="defaultRegisteredRole"
          class="gba-select"
        >
          <option value="player">{{ t('nav.role.player') }}</option>
          <option value="creator">{{ t('nav.role.creator') }}</option>
        </select>
      </div>

      <label class="flex min-h-11 cursor-pointer items-center gap-3 border-2 border-[#1E293B] bg-[#FFFDF5] px-3.5 py-2.5 text-sm font-semibold text-[#1E293B] sm:mt-7">
        <input
          v-model="draft.allowGuestJoin"
          name="allowGuestJoin"
          type="checkbox"
          class="h-5 w-5 accent-[#2563EB]"
        />
        <span>{{ t('admin.policy.allowGuestJoin') }}</span>
      </label>

      <label class="flex min-h-11 cursor-pointer items-center gap-3 border-2 border-[#1E293B] bg-[#FFFDF5] px-3.5 py-2.5 text-sm font-semibold text-[#1E293B] sm:mt-7">
        <input
          v-model="draft.allowAnonymousSolo"
          name="allowAnonymousSolo"
          type="checkbox"
          class="h-5 w-5 accent-[#2563EB]"
        />
        <span>{{ t('admin.policy.allowAnonymousSolo') }}</span>
      </label>
    </div>

    <div class="space-y-1.5">
      <label class="flex min-h-11 cursor-pointer items-center gap-3 border-2 border-[#1E293B] bg-[#FFFDF5] px-3.5 py-2.5 text-sm font-semibold text-[#1E293B]">
        <input
          v-model="draft.allowWanRooms"
          name="allowWanRooms"
          type="checkbox"
          class="h-5 w-5 accent-[#2563EB]"
        />
        <span>{{ t('admin.policy.allowWanRooms') }}</span>
      </label>
      <p
        v-if="systemStore.networkInfo && !systemStore.networkInfo.wanEnabled"
        class="text-xs font-medium text-[#78350F]"
      >
        {{ t('admin.policy.allowWanHintUnconfigured') }}
      </p>
    </div>

    <div class="space-y-3">
      <h3 class="font-pixel text-lg font-bold text-[#1E293B]">{{ t('admin.policy.capabilitiesTitle') }}</h3>
      <div class="gba-table-wrap">
        <table class="gba-table">
          <thead>
            <tr>
              <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capCreateQuiz') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capHostRoom') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capPlaySolo') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td class="px-4 py-3 font-bold text-[#1E293B]">{{ t('nav.role.player') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canCreateQuiz"
                  name="playerCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canHostRoom"
                  name="playerCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canPlayPublicSolo"
                  name="playerCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
            </tr>
            <tr>
              <td class="px-4 py-3 font-bold text-[#1E293B]">{{ t('nav.role.creator') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canCreateQuiz"
                  name="creatorCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canHostRoom"
                  name="creatorCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canPlayPublicSolo"
                  name="creatorCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-5 w-5 accent-[#2563EB]"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="flex justify-end border-t-2 border-[#E7DEC0] pt-4">
      <button
        type="submit"
        :disabled="adminStore.savingPolicy"
        class="gba-btn gba-btn-primary px-5 py-2.5"
      >
        <Save class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ adminStore.savingPolicy ? t('admin.policy.saving') : t('admin.policy.save') }}</span>
      </button>
    </div>
  </form>
</template>
