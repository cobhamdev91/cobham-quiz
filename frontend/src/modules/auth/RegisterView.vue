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
  <section class="cb-dialog p-6 sm:p-7">
    <div class="mb-6 flex items-center gap-3 border-b-2 border-[var(--cb-px-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-px-emerald-border)] bg-[var(--cb-px-emerald-bg)]">
        <PixelIcon name="scroll" size="md" />
      </div>
      <div class="min-w-0">
        <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)]">
          {{ t('auth.registerTitle') }}
        </h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-px-muted)]">
          {{ t('auth.registerSubtitle') }}
        </p>
      </div>
    </div>

    <div v-if="isClosed" class="cb-alert-warn p-4 text-sm">
      <div class="mb-1.5 flex items-center gap-2 font-bold">
        <Lock class="h-4 w-4 text-[var(--cb-px-amber)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('auth.registerClosedTitle') }}</span>
      </div>
      <p class="text-xs leading-relaxed">{{ t('auth.registerClosedBody') }}</p>
      <div class="mt-4">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </div>

    <div v-else-if="submittedPending" role="status" class="cb-alert-success p-4 text-sm">
      <div class="mb-1.5 flex items-center gap-2 font-bold">
        <CheckCircle2 class="h-4 w-4 text-[var(--cb-px-emerald)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('auth.registerPendingSuccess') }}</span>
      </div>
      <div class="mt-4">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </div>

    <div v-else>
      <div
        v-if="isApproval"
        class="cb-alert-warn mb-5 flex items-start gap-2.5 p-3.5 text-xs font-medium"
      >
        <Clock class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-px-amber)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('auth.registerApprovalNotice') }}</span>
      </div>

      <div
        v-if="authStore.errorMessage"
        role="alert"
        class="cb-alert-error mb-5 flex items-start gap-2.5 p-3.5 text-sm font-medium"
      >
        <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-px-crimson)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ authStore.errorMessage }}</span>
      </div>

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <div>
          <label for="reg-email" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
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
            class="cb-input"
          />
        </div>

        <div>
          <label for="reg-username" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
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
            class="cb-input"
          />
        </div>

        <div>
          <label for="reg-password" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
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
            class="cb-input"
          />
        </div>

        <button
          type="submit"
          :disabled="authStore.loading"
          class="cb-btn cb-btn-primary min-h-11 w-full text-sm font-extrabold"
        >
          {{ authStore.loading ? t('auth.registerLoading') : t('auth.registerSubmit') }}
        </button>
      </form>

      <p class="mt-6 flex items-center justify-between border-t-2 border-[var(--cb-px-border-steel)] pt-4 text-xs text-[var(--cb-px-muted)]">
        <span>{{ t('auth.hasAccount') }}</span>
        <RouterLink
          to="/login"
          class="inline-flex min-h-10 items-center font-bold text-[var(--cb-px-cyan)] hover:underline"
          @click="playNav"
        >
          {{ t('auth.goLogin') }}
        </RouterLink>
      </p>
    </div>
  </section>
</template>
