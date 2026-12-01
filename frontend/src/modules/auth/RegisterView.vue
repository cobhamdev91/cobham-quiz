<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { CheckCircle2, Clock, Lock, ShieldAlert } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()
const { playSuccess, playError, playNav } = useRetroSfx()

const email = ref('')
const username = ref('')
const password = ref('')
const submittedPending = ref(false)

const isClosed = computed(() => systemStore.capabilities.registrationMode === 'closed')
const isApproval = computed(() => systemStore.capabilities.registrationMode === 'approval')

async function handleSubmit(): Promise<void> {
  submittedPending.value = false
  const result = await authStore.register(email.value.trim(), username.value.trim(), password.value)
  if (!result.ok) {
    playError()
    return
  }
  playSuccess()
  if (result.pendingApproval) {
    submittedPending.value = true
    return
  }
  await router.push('/')
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="gba-dialog p-6 sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#15803D] text-white shadow-[2px_2px_0_#1E293B]"
        >
          <PixelIcon name="scroll" size="md" />
        </div>
        <div>
          <h1 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
            {{ t('auth.registerTitle') }}
          </h1>
          <p class="text-sm text-[#475569]">{{ t('auth.registerSubtitle') }}</p>
        </div>
      </div>

      <div
        v-if="isClosed"
        class="gba-alert-warn p-4 text-sm"
      >
        <div class="mb-1.5 flex items-center gap-2 font-bold">
          <Lock class="h-4 w-4 text-[#78350F]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.registerClosedTitle') }}</span>
        </div>
        <p>{{ t('auth.registerClosedBody') }}</p>
        <div class="mt-4">
          <RouterLink to="/login" class="gba-btn gba-btn-primary" @click="playNav">
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <div
        v-else-if="submittedPending"
        role="status"
        class="gba-alert-success p-4 text-sm"
      >
        <div class="mb-1.5 flex items-center gap-2 font-bold">
          <CheckCircle2 class="h-4 w-4 text-[#15803D]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.registerPendingSuccess') }}</span>
        </div>
        <div class="mt-4">
          <RouterLink to="/login" class="gba-btn gba-btn-primary" @click="playNav">
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <div v-else>
        <div
          v-if="isApproval"
          class="gba-alert-warn mb-5 flex items-start gap-2.5 p-3.5 text-sm font-medium"
        >
          <Clock class="mt-0.5 h-4 w-4 shrink-0 text-[#78350F]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.registerApprovalNotice') }}</span>
        </div>

        <div
          v-if="authStore.errorMessage"
          role="alert"
          class="gba-alert-error mb-5 flex items-start gap-2.5 p-3.5 text-sm font-medium"
        >
          <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[#DC2626]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ authStore.errorMessage }}</span>
        </div>

        <form class="space-y-4" @submit.prevent="handleSubmit">
          <div>
            <label for="reg-email" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
              {{ t('auth.emailLabel') }}
            </label>
            <input
              id="reg-email"
              v-model="email"
              name="email"
              type="email"
              autocomplete="email"
              required
              :placeholder="t('auth.emailPlaceholder')"
              class="gba-input"
            />
          </div>

          <div>
            <label for="reg-username" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
              {{ t('auth.usernameLabel') }}
            </label>
            <input
              id="reg-username"
              v-model="username"
              name="username"
              type="text"
              autocomplete="username"
              required
              :placeholder="t('auth.usernamePlaceholder')"
              class="gba-input"
            />
          </div>

          <div>
            <label for="reg-password" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
              {{ t('auth.passwordLabel') }}
            </label>
            <input
              id="reg-password"
              v-model="password"
              name="password"
              type="password"
              autocomplete="new-password"
              minlength="8"
              required
              :placeholder="t('auth.passwordPlaceholder')"
              class="gba-input"
            />
          </div>

          <button
            type="submit"
            :disabled="authStore.loading"
            class="gba-btn gba-btn-primary w-full text-lg"
          >
            {{ authStore.loading ? t('auth.registerLoading') : t('auth.registerSubmit') }}
          </button>
        </form>

        <p class="mt-6 flex items-center justify-between border-t-2 border-[#E7DEC0] pt-5 text-sm text-[#475569]">
          <span>{{ t('auth.hasAccount') }}</span>
          <RouterLink
            to="/login"
            class="inline-flex min-h-11 items-center font-semibold text-[#1D4ED8] underline decoration-2 underline-offset-4 hover:text-[#1E3A8A]"
            @click="playNav"
          >
            {{ t('auth.goLogin') }}
          </RouterLink>
        </p>
      </div>
    </div>
  </section>
</template>
