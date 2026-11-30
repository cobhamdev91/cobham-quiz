<script setup lang="ts">
import { onMounted } from 'vue'
import { RouterLink, RouterView, useRouter } from 'vue-router'
import { GraduationCap, LogIn, LogOut, Shield, UserPlus, Users } from 'lucide-vue-next'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()

onMounted(async () => {
  if (!systemStore.loaded) {
    await systemStore.bootstrap()
  }
  if (!authStore.initialized) {
    await authStore.initSession()
  }
})

async function handleLogout(): Promise<void> {
  await authStore.logout()
  await router.push('/login')
}
</script>

<template>
  <div class="min-h-screen bg-slate-50 text-slate-900">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-teal-700 focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-white"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <header class="border-b border-slate-200 bg-white">
      <div class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-4 py-3 sm:px-6">
        <RouterLink to="/" class="flex items-center gap-2.5 text-slate-900">
          <span class="flex h-10 w-10 items-center justify-center rounded-xl bg-teal-700 text-white">
            <GraduationCap class="h-5 w-5" aria-hidden="true" />
          </span>
          <span>
            <span class="block text-base font-bold leading-tight">{{ t('app.name') }}</span>
            <span class="block text-xs text-slate-500">{{ t('app.tagline') }}</span>
          </span>
        </RouterLink>

        <nav class="flex flex-wrap items-center gap-2 text-sm">
          <RouterLink
            to="/"
            class="inline-flex min-h-10 items-center rounded-lg px-3 py-2 font-medium text-slate-700 transition-colors hover:bg-slate-100"
          >
            {{ t('nav.home') }}
          </RouterLink>

          <RouterLink
            v-if="authStore.isAdmin"
            to="/admin"
            class="inline-flex min-h-10 items-center gap-1.5 rounded-lg bg-teal-50 px-3 py-2 font-semibold text-teal-800 transition-colors hover:bg-teal-100"
          >
            <Shield class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('nav.admin') }}</span>
          </RouterLink>

          <template v-if="!authStore.isAuthenticated">
            <RouterLink
              v-if="systemStore.capabilities.allowGuestJoin"
              to="/guest"
              class="inline-flex min-h-10 items-center gap-1.5 rounded-lg px-3 py-2 font-medium text-slate-700 transition-colors hover:bg-slate-100"
            >
              <Users class="h-4 w-4 text-amber-600" aria-hidden="true" />
              <span>{{ t('nav.guest') }}</span>
            </RouterLink>
            <RouterLink
              v-if="systemStore.capabilities.registrationMode !== 'closed'"
              to="/register"
              class="inline-flex min-h-10 items-center gap-1.5 rounded-lg px-3 py-2 font-medium text-slate-700 transition-colors hover:bg-slate-100"
            >
              <UserPlus class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.register') }}</span>
            </RouterLink>
            <RouterLink
              to="/login"
              class="inline-flex min-h-10 items-center gap-1.5 rounded-lg bg-teal-700 px-3.5 py-2 font-semibold text-white transition-colors hover:bg-teal-800"
            >
              <LogIn class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.login') }}</span>
            </RouterLink>
          </template>

          <div v-else class="flex items-center gap-2">
            <span class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-700">
              {{ authStore.user?.username || authStore.user?.guestName }}
              <span class="ml-1 text-teal-700">({{ t(`nav.role.${authStore.user?.role ?? 'player'}`) }})</span>
            </span>
            <button
              type="button"
              class="inline-flex min-h-10 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 transition-colors hover:bg-slate-100"
              @click="handleLogout"
            >
              <LogOut class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.logout') }}</span>
            </button>
          </div>
        </nav>
      </div>
    </header>

    <main id="main-content">
      <RouterView />
    </main>
  </div>
</template>

