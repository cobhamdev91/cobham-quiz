<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { CheckCircle2, Lock, ShieldAlert, UserPlus, Clock } from 'lucide-vue-next'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()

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
    return
  }
  if (result.pendingApproval) {
    submittedPending.value = true
    return
  }
  await router.push('/')
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div class="flex h-11 w-11 items-center justify-center rounded-xl bg-teal-50 text-teal-700">
          <UserPlus class="h-5 w-5" aria-hidden="true" />
        </div>
        <div>
          <h1 class="text-xl font-bold text-slate-900">{{ t('auth.registerTitle') }}</h1>
          <p class="text-sm text-slate-600">{{ t('auth.registerSubtitle') }}</p>
        </div>
      </div>

      <div
        v-if="isClosed"
        class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900"
      >
        <div class="mb-1.5 flex items-center gap-2 font-semibold">
          <Lock class="h-4 w-4 text-amber-700" aria-hidden="true" />
          <span>{{ t('auth.registerClosedTitle') }}</span>
        </div>
        <p class="text-amber-800">{{ t('auth.registerClosedBody') }}</p>
        <div class="mt-4">
          <RouterLink
            to="/login"
            class="inline-flex min-h-11 items-center justify-center rounded-xl bg-teal-700 px-4 py-2 text-sm font-semibold text-white hover:bg-teal-800"
          >
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <div
        v-else-if="submittedPending"
        role="status"
        class="rounded-xl border border-emerald-200 bg-emerald-50 p-4 text-sm text-emerald-900"
      >
        <div class="mb-1.5 flex items-center gap-2 font-semibold">
          <CheckCircle2 class="h-4 w-4 text-emerald-700" aria-hidden="true" />
          <span>{{ t('auth.registerPendingSuccess') }}</span>
        </div>
        <div class="mt-4">
          <RouterLink
            to="/login"
            class="inline-flex min-h-11 items-center justify-center rounded-xl bg-teal-700 px-4 py-2 text-sm font-semibold text-white hover:bg-teal-800"
          >
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <div v-else>
        <div
          v-if="isApproval"
          class="mb-5 flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 p-3.5 text-sm text-amber-900"
        >
          <Clock class="mt-0.5 h-4 w-4 shrink-0 text-amber-700" aria-hidden="true" />
          <span>{{ t('auth.registerApprovalNotice') }}</span>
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
            <label for="reg-email" class="mb-1.5 block text-sm font-medium text-slate-800">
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
              class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
            />
          </div>

          <div>
            <label for="reg-username" class="mb-1.5 block text-sm font-medium text-slate-800">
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
              class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
            />
          </div>

          <div>
            <label for="reg-password" class="mb-1.5 block text-sm font-medium text-slate-800">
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
              class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-600/20"
            />
          </div>

          <button
            type="submit"
            :disabled="authStore.loading"
            class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-teal-700 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-teal-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-teal-600 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {{ authStore.loading ? t('auth.registerLoading') : t('auth.registerSubmit') }}
          </button>
        </form>

        <p class="mt-6 flex items-center justify-between border-t border-slate-100 pt-5 text-sm text-slate-600">
          <span>{{ t('auth.hasAccount') }}</span>
          <RouterLink to="/login" class="font-semibold text-teal-700 hover:text-teal-800">
            {{ t('auth.goLogin') }}
          </RouterLink>
        </p>
      </div>
    </div>
  </section>
</template>
