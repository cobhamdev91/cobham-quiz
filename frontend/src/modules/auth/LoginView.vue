<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { ShieldAlert, UserPlus, Users } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()
const route = useRoute()
const { playSuccess, playError, playNav } = useRetroSfx()

const identifier = ref('')
const password = ref('')

async function handleSubmit(): Promise<void> {
  const ok = await authStore.login(identifier.value.trim(), password.value)
  if (!ok) {
    playError()
    return
  }
  playSuccess()
  const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
    ? route.query.redirect
    : '/'
  await router.push(redirect)
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="gba-dialog p-6 sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#2563EB] text-white shadow-[2px_2px_0_#1E293B]"
        >
          <PixelIcon name="controller" size="md" />
        </div>
        <div>
          <h1 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
            {{ t('auth.loginTitle') }}
          </h1>
          <p class="text-sm text-[#475569]">{{ t('auth.loginSubtitle') }}</p>
        </div>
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
          <label for="login-identifier" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
            {{ t('auth.identifierLabel') }}
          </label>
          <input
            id="login-identifier"
            v-model="identifier"
            name="identifier"
            type="text"
            autocomplete="username"
            required
            :placeholder="t('auth.identifierPlaceholder')"
            class="gba-input"
          />
        </div>

        <div>
          <label for="login-password" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
            {{ t('auth.passwordLabel') }}
          </label>
          <input
            id="login-password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="current-password"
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
          {{ authStore.loading ? t('auth.loginLoading') : t('auth.loginSubmit') }}
        </button>
      </form>

      <div class="mt-6 space-y-3 border-t-2 border-[#E7DEC0] pt-5 text-sm">
        <p v-if="systemStore.capabilities.registrationMode !== 'closed'" class="flex items-center justify-between gap-2 text-[#475569]">
          <span>{{ t('auth.noAccount') }}</span>
          <RouterLink
            to="/register"
            class="inline-flex min-h-11 items-center gap-1.5 font-semibold text-[#1D4ED8] underline decoration-2 underline-offset-4 hover:text-[#1E3A8A]"
            @click="playNav"
          >
            <UserPlus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('auth.goRegister') }}</span>
          </RouterLink>
        </p>

        <RouterLink
          v-if="systemStore.capabilities.allowGuestJoin"
          to="/guest"
          class="gba-btn gba-btn-secondary w-full"
          @click="playNav"
        >
          <Users class="h-4 w-4 text-[#D97706]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.orGuest') }}</span>
        </RouterLink>
      </div>
    </div>
  </section>
</template>
