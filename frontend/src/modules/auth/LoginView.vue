<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { LogIn, ShieldAlert, UserPlus, Users } from 'lucide-vue-next'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()
const route = useRoute()

const identifier = ref('')
const password = ref('')

async function handleSubmit(): Promise<void> {
  const ok = await authStore.login(identifier.value.trim(), password.value)
  if (!ok) {
    return
  }
  const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
    ? route.query.redirect
    : '/'
  await router.push(redirect)
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div class="flex h-11 w-11 items-center justify-center rounded-xl bg-teal-50 text-teal-700">
          <LogIn class="h-5 w-5" aria-hidden="true" />
        </div>
        <div>
          <h1 class="text-xl font-bold text-slate-900">{{ t('auth.loginTitle') }}</h1>
          <p class="text-sm text-slate-600">{{ t('auth.loginSubtitle') }}</p>
        </div>
      </div>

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
          <label for="login-identifier" class="mb-1.5 block text-sm font-medium text-slate-800">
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
            class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
          />
        </div>

        <div>
          <label for="login-password" class="mb-1.5 block text-sm font-medium text-slate-800">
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
            class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
          />
        </div>

        <button
          type="submit"
          :disabled="authStore.loading"
          class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-teal-700 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-teal-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-teal-600 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
        >
          {{ authStore.loading ? t('auth.loginLoading') : t('auth.loginSubmit') }}
        </button>
      </form>

      <div class="mt-6 space-y-3 border-t border-slate-100 pt-5 text-sm">
        <p v-if="systemStore.capabilities.registrationMode !== 'closed'" class="flex items-center justify-between text-slate-600">
          <span>{{ t('auth.noAccount') }}</span>
          <RouterLink
            to="/register"
            class="inline-flex items-center gap-1.5 font-semibold text-teal-700 hover:text-teal-800"
          >
            <UserPlus class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('auth.goRegister') }}</span>
          </RouterLink>
        </p>

        <RouterLink
          v-if="systemStore.capabilities.allowGuestJoin"
          to="/guest"
          class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl border border-slate-300 bg-slate-50 px-4 py-2.5 font-medium text-slate-800 transition-colors hover:bg-slate-100"
        >
          <Users class="h-4 w-4 text-teal-700" aria-hidden="true" />
          <span>{{ t('auth.orGuest') }}</span>
        </RouterLink>
      </div>
    </div>
  </section>
</template>

