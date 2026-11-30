<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { Lock, ShieldAlert, Users } from 'lucide-vue-next'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()

const nickname = ref('')
const roomCode = ref('')

async function handleSubmit(): Promise<void> {
  const ok = await authStore.guestJoin(nickname.value.trim(), roomCode.value.trim())
  if (ok) {
    await router.push('/')
  }
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div class="flex h-11 w-11 items-center justify-center rounded-xl bg-amber-50 text-amber-700">
          <Users class="h-5 w-5" aria-hidden="true" />
        </div>
        <div>
          <h1 class="text-xl font-bold text-slate-900">{{ t('auth.guestTitle') }}</h1>
          <p class="text-sm text-slate-600">{{ t('auth.guestSubtitle') }}</p>
        </div>
      </div>

      <div
        v-if="!systemStore.capabilities.allowGuestJoin"
        class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900"
      >
        <div class="mb-1.5 flex items-center gap-2 font-semibold">
          <Lock class="h-4 w-4 text-amber-700" aria-hidden="true" />
          <span>{{ t('auth.guestDisabledTitle') }}</span>
        </div>
        <p class="text-amber-800">{{ t('auth.guestDisabledBody') }}</p>
        <div class="mt-4">
          <RouterLink
            to="/login"
            class="inline-flex min-h-11 items-center justify-center rounded-xl bg-teal-700 px-4 py-2 text-sm font-semibold text-white hover:bg-teal-800"
          >
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <template v-else>
        <div
          v-if="authStore.errorMessage"
          role="alert"
          class="mb-5 flex items-start gap-2.5 rounded-xl border border-red-200 bg-red-50 p-3.5 text-sm text-red-800"
        >
          <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-red-600" aria-hidden="true" />
          <span>{{ authStore.errorMessage }}</span>
        </div>

        <form class="space-y-4" @submit.prevent="handleSubmit">
          <div>
            <label for="guest-nickname" class="mb-1.5 block text-sm font-medium text-slate-800">
              {{ t('auth.nicknameLabel') }}
            </label>
            <input
              id="guest-nickname"
              v-model="nickname"
              name="nickname"
              type="text"
              minlength="2"
              maxlength="32"
              required
              :placeholder="t('auth.nicknamePlaceholder')"
              class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
            />
          </div>

          <div>
            <label for="guest-room-code" class="mb-1.5 block text-sm font-medium text-slate-800">
              {{ t('auth.roomCodeLabel') }}
            </label>
            <input
              id="guest-room-code"
              v-model="roomCode"
              name="roomCode"
              type="text"
              maxlength="12"
              :placeholder="t('auth.roomCodePlaceholder')"
              class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm uppercase text-slate-900 placeholder:normal-case placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
            />
          </div>

          <button
            type="submit"
            :disabled="authStore.loading"
            class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-amber-600 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-amber-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-600 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {{ t('auth.guestSubmit') }}
          </button>
        </form>
      </template>
    </div>
  </section>
</template>

