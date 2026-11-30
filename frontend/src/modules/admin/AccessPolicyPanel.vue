<script setup lang="ts">
import { reactive, watch } from 'vue'
import { CheckCircle2, Save } from 'lucide-vue-next'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { AccessPolicy } from '@/shared/types/api'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()

const draft = reactive<AccessPolicy>({
  registrationMode: adminStore.policy.registrationMode,
  defaultRegisteredRole: adminStore.policy.defaultRegisteredRole,
  allowGuestJoin: adminStore.policy.allowGuestJoin,
  allowAnonymousSolo: adminStore.policy.allowAnonymousSolo,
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
    draft.roleCapabilities.player = { ...next.roleCapabilities.player }
    draft.roleCapabilities.creator = { ...next.roleCapabilities.creator }
  },
  { deep: true },
)

async function handleSave(): Promise<void> {
  await adminStore.savePolicy({
    registrationMode: draft.registrationMode,
    defaultRegisteredRole: draft.defaultRegisteredRole,
    allowGuestJoin: draft.allowGuestJoin,
    allowAnonymousSolo: draft.allowAnonymousSolo,
    roleCapabilities: {
      player: { ...draft.roleCapabilities.player },
      creator: { ...draft.roleCapabilities.creator },
    },
  })
}
</script>

<template>
  <form
    data-testid="access-policy-form"
    class="space-y-6 rounded-2xl border border-slate-200 bg-white p-6"
    @submit.prevent="handleSave"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="text-lg font-bold text-slate-900">{{ t('admin.policy.heading') }}</h2>
      <div
        v-if="adminStore.successMessage"
        role="status"
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800"
      >
        <CheckCircle2 class="h-4 w-4 text-emerald-600" aria-hidden="true" />
        <span>{{ adminStore.successMessage }}</span>
      </div>
    </div>

    <fieldset class="space-y-2.5">
      <legend class="text-sm font-semibold text-slate-800">{{ t('admin.policy.registrationMode') }}</legend>
      <div class="grid gap-3 sm:grid-cols-3">
        <label class="flex min-h-11 items-center gap-2.5 rounded-xl border border-slate-200 p-3 text-sm text-slate-800 hover:border-teal-400">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="open"
            class="h-4 w-4 accent-teal-700"
          />
          <span>{{ t('admin.policy.modeOpen') }}</span>
        </label>
        <label class="flex min-h-11 items-center gap-2.5 rounded-xl border border-slate-200 p-3 text-sm text-slate-800 hover:border-teal-400">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="approval"
            class="h-4 w-4 accent-teal-700"
          />
          <span>{{ t('admin.policy.modeApproval') }}</span>
        </label>
        <label class="flex min-h-11 items-center gap-2.5 rounded-xl border border-slate-200 p-3 text-sm text-slate-800 hover:border-teal-400">
          <input
            v-model="draft.registrationMode"
            type="radio"
            name="registrationMode"
            value="closed"
            class="h-4 w-4 accent-teal-700"
          />
          <span>{{ t('admin.policy.modeClosed') }}</span>
        </label>
      </div>
    </fieldset>

    <div class="grid gap-4 sm:grid-cols-3">
      <div>
        <label for="policy-default-role" class="mb-1.5 block text-sm font-semibold text-slate-800">
          {{ t('admin.policy.defaultRole') }}
        </label>
        <select
          id="policy-default-role"
          v-model="draft.defaultRegisteredRole"
          name="defaultRegisteredRole"
          class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
        >
          <option value="player">{{ t('nav.role.player') }}</option>
          <option value="creator">{{ t('nav.role.creator') }}</option>
        </select>
      </div>

      <label class="flex min-h-11 items-center gap-3 rounded-xl border border-slate-200 px-3.5 py-2.5 text-sm font-medium text-slate-800 sm:mt-6">
        <input
          v-model="draft.allowGuestJoin"
          name="allowGuestJoin"
          type="checkbox"
          class="h-4 w-4 accent-teal-700"
        />
        <span>{{ t('admin.policy.allowGuestJoin') }}</span>
      </label>

      <label class="flex min-h-11 items-center gap-3 rounded-xl border border-slate-200 px-3.5 py-2.5 text-sm font-medium text-slate-800 sm:mt-6">
        <input
          v-model="draft.allowAnonymousSolo"
          name="allowAnonymousSolo"
          type="checkbox"
          class="h-4 w-4 accent-teal-700"
        />
        <span>{{ t('admin.policy.allowAnonymousSolo') }}</span>
      </label>
    </div>

    <div class="space-y-3">
      <h3 class="text-sm font-semibold text-slate-800">{{ t('admin.policy.capabilitiesTitle') }}</h3>
      <div class="overflow-x-auto rounded-xl border border-slate-200">
        <table class="w-full text-left text-sm">
          <thead class="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
            <tr>
              <th class="px-4 py-3">{{ t('admin.users.colRole') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capCreateQuiz') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capHostRoom') }}</th>
              <th class="px-4 py-3">{{ t('admin.policy.capPlaySolo') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr>
              <td class="px-4 py-3 font-medium text-slate-900">{{ t('nav.role.player') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canCreateQuiz"
                  name="playerCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canHostRoom"
                  name="playerCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.player.canPlayPublicSolo"
                  name="playerCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.player')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
            </tr>
            <tr>
              <td class="px-4 py-3 font-medium text-slate-900">{{ t('nav.role.creator') }}</td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canCreateQuiz"
                  name="creatorCanCreateQuiz"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capCreateQuiz')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canHostRoom"
                  name="creatorCanHostRoom"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capHostRoom')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
              <td class="px-4 py-3">
                <input
                  v-model="draft.roleCapabilities.creator.canPlayPublicSolo"
                  name="creatorCanPlayPublicSolo"
                  type="checkbox"
                  :aria-label="`${t('nav.role.creator')} - ${t('admin.policy.capPlaySolo')}`"
                  class="h-4 w-4 accent-teal-700"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="flex justify-end">
      <button
        type="submit"
        :disabled="adminStore.savingPolicy"
        class="inline-flex min-h-11 items-center gap-2 rounded-xl bg-teal-700 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-teal-800 disabled:cursor-not-allowed disabled:opacity-60"
      >
        <Save class="h-4 w-4" aria-hidden="true" />
        <span>{{ adminStore.savingPolicy ? t('admin.policy.saving') : t('admin.policy.save') }}</span>
      </button>
    </div>
  </form>
</template>

