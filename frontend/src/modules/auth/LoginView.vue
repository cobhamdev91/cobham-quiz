<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { Alert, Button, Input, PixelIcon } from '@cobham/ui-vue'
import { UserPlus, Users } from 'lucide-vue-next'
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
  <section class="cb-dialog p-6 sm:p-7">
    <div class="mb-6 flex items-center gap-3 border-b-2 border-[var(--cb-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-info-border)] bg-[var(--cb-info-bg)]">
        <PixelIcon name="controller" :size="24" />
      </div>
      <div class="min-w-0">
        <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
          {{ t('auth.loginTitle') }}
        </h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-muted)]">
          {{ t('auth.loginSubtitle') }}
        </p>
      </div>
    </div>

    <Alert v-if="authStore.errorMessage" tone="danger" class="mb-5 text-sm font-medium">
      {{ authStore.errorMessage }}
    </Alert>

    <form class="space-y-4" @submit.prevent="handleSubmit">
      <div>
        <label for="login-identifier" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
          {{ t('auth.identifierLabel') }}
        </label>
        <Input
          id="login-identifier"
          v-model="identifier"
          name="identifier"
          type="text"
          autocomplete="username"
          required
          :placeholder="t('auth.identifierPlaceholder')"
        />
      </div>

      <div>
        <label for="login-password" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
          {{ t('auth.passwordLabel') }}
        </label>
        <Input
          id="login-password"
          v-model="password"
          name="password"
          type="password"
          autocomplete="current-password"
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
        {{ authStore.loading ? t('auth.loginLoading') : t('auth.loginSubmit') }}
      </Button>
    </form>

    <div class="mt-6 space-y-3 border-t-2 border-[var(--cb-border-steel)] pt-4 text-xs">
      <p
        v-if="systemStore.capabilities.registrationMode !== 'closed'"
        class="flex items-center justify-between gap-2 text-[var(--cb-muted)]"
      >
        <span>{{ t('auth.noAccount') }}</span>
        <RouterLink
          to="/register"
          class="inline-flex min-h-10 items-center gap-1.5 font-bold text-[var(--cb-info-fg)] hover:underline"
          @click="playNav"
        >
          <UserPlus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.goRegister') }}</span>
        </RouterLink>
      </p>

      <RouterLink
        v-if="systemStore.capabilities.allowGuestJoin"
        to="/guest"
        class="cb-btn cb-btn-secondary min-h-11 w-full"
        @click="playNav"
      >
        <Users class="h-4 w-4 text-[var(--cb-warn-fg)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('auth.orGuest') }}</span>
      </RouterLink>
    </div>
  </section>
</template>
