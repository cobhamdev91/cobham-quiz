<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { Alert, Button, Input, PixelIcon } from '@cobham/ui-vue'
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
    <div class="mb-6 flex items-center gap-3 border-b-2 border-[var(--cb-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-primary-border)] bg-[var(--cb-primary-bg)]">
        <PixelIcon name="scroll" :size="24" />
      </div>
      <div class="min-w-0">
        <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
          {{ t('auth.registerTitle') }}
        </h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-muted)]">
          {{ t('auth.registerSubtitle') }}
        </p>
      </div>
    </div>

    <Alert v-if="isClosed" tone="warn" :title="t('auth.registerClosedTitle')">
      <p class="text-xs leading-relaxed">{{ t('auth.registerClosedBody') }}</p>
      <div class="mt-4">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </Alert>

    <Alert v-else-if="submittedPending" tone="success" :title="t('auth.registerPendingSuccess')">
      <div class="mt-3">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </Alert>

    <div v-else>
      <Alert v-if="isApproval" tone="warn" class="mb-5 text-xs font-medium">
        {{ t('auth.registerApprovalNotice') }}
      </Alert>

      <Alert v-if="authStore.errorMessage" tone="danger" class="mb-5 text-sm font-medium">
        {{ authStore.errorMessage }}
      </Alert>

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <div>
          <label for="reg-email" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
            {{ t('auth.emailLabel') }}
          </label>
          <Input
            id="reg-email"
            v-model="email"
            name="email"
            type="email"
            autocomplete="email"
            required
            :placeholder="t('auth.emailPlaceholder')"
          />
        </div>

        <div>
          <label for="reg-username" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
            {{ t('auth.usernameLabel') }}
          </label>
          <Input
            id="reg-username"
            v-model="username"
            name="username"
            type="text"
            autocomplete="username"
            required
            :placeholder="t('auth.usernamePlaceholder')"
          />
        </div>

        <div>
          <label for="reg-password" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
            {{ t('auth.passwordLabel') }}
          </label>
          <Input
            id="reg-password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="new-password"
            minlength="8"
            required
            :placeholder="t('auth.passwordPlaceholder')"
          />
        </div>

        <Button
          type="submit"
          variant="primary"
          block
          :disabled="authStore.loading"
          class="min-h-11 text-sm font-extrabold"
        >
          {{ authStore.loading ? t('auth.registerLoading') : t('auth.registerSubmit') }}
        </Button>
      </form>

      <p class="mt-6 flex items-center justify-between border-t-2 border-[var(--cb-border-steel)] pt-4 text-xs text-[var(--cb-muted)]">
        <span>{{ t('auth.hasAccount') }}</span>
        <RouterLink
          to="/login"
          class="inline-flex min-h-10 items-center font-bold text-[var(--cb-info-fg)] hover:underline"
          @click="playNav"
        >
          {{ t('auth.goLogin') }}
        </RouterLink>
      </p>
    </div>
  </section>
</template>
