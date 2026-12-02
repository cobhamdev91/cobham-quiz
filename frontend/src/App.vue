<script setup lang="ts">
import { onMounted } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { History, LogIn, LogOut, Shield, UserPlus, Users } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const router = useRouter()
const route = useRoute()
const { isMuted, toggleMute, playNav } = useRetroSfx()

onMounted(async () => {
  if (!systemStore.loaded) {
    await systemStore.bootstrap()
  }
  if (!authStore.initialized) {
    await authStore.initSession()
  }
})

async function handleLogout(): Promise<void> {
  playNav()
  await authStore.logout()
  await router.push('/login')
}

function isRouteActive(prefix: string): boolean {
  if (prefix === '/') {
    return route.path === '/'
  }
  return route.path.startsWith(prefix)
}
</script>

<template>
  <div class="gba-bg-grid min-h-screen text-[#1E293B]">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:inline-flex focus:min-h-11 focus:items-center focus:border-[3px] focus:border-[#1E293B] focus:bg-[#2563EB] focus:px-4 focus:py-2 focus:font-pixel focus:text-base focus:font-bold focus:text-white focus:shadow-[3px_3px_0_#1E293B]"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <header class="border-b-[3px] border-[#1E293B] bg-[#FFFDF5]">
      <div class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <RouterLink
          to="/"
          class="flex min-h-11 items-center gap-3 text-[#1E293B] transition-transform duration-75 hover:-translate-y-px"
          @click="playNav"
        >
          <span
            class="flex h-11 w-11 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#2563EB] text-white shadow-[2px_2px_0_#1E293B]"
          >
            <PixelIcon name="controller" size="md" />
          </span>
          <span>
            <span class="block font-pixel text-xl font-extrabold uppercase tracking-[0.03em] leading-none text-[#1E293B]">
              {{ t('app.name') }}
            </span>
            <span class="mt-0.5 block text-xs font-medium text-[#475569]">
              {{ t('app.tagline') }}
            </span>
          </span>
        </RouterLink>

        <nav class="flex flex-wrap items-center gap-2">
          <RouterLink
            to="/"
            class="gba-btn px-3 py-2"
            :class="isRouteActive('/') ? 'gba-btn-primary' : 'gba-btn-secondary'"
            @click="playNav"
          >
            {{ t('nav.home') }}
          </RouterLink>

          <RouterLink
            to="/rooms"
            class="gba-btn px-3 py-2"
            :class="isRouteActive('/rooms') ? 'gba-btn-primary' : 'gba-btn-ghost'"
            @click="playNav"
          >
            <Users class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('nav.rooms') }}</span>
          </RouterLink>

          <RouterLink
            v-if="authStore.isAuthenticated && !authStore.isGuest"
            to="/history"
            class="gba-btn px-3 py-2"
            :class="isRouteActive('/history') ? 'gba-btn-primary' : 'gba-btn-ghost'"
            @click="playNav"
          >
            <History class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('nav.history') }}</span>
          </RouterLink>

          <RouterLink
            v-if="authStore.isAdmin"
            to="/admin"
            class="gba-btn px-3 py-2"
            :class="isRouteActive('/admin') ? 'gba-btn-primary' : 'gba-btn-ghost'"
            @click="playNav"
          >
            <Shield class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('nav.admin') }}</span>
          </RouterLink>

          <button
            type="button"
            data-testid="sfx-toggle"
            :data-sfx-state="isMuted ? 'muted' : 'active'"
            :aria-pressed="!isMuted"
            :aria-label="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
            :title="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
            class="gba-btn min-w-11 px-3 py-2"
            :class="isMuted ? 'gba-btn-ghost' : 'bg-[#FEF3C7] text-[#1E293B] hover:bg-[#F59E0B]'"
            @click="toggleMute"
          >
            <PixelIcon :name="isMuted ? 'sound-off' : 'sound-on'" size="sm" />
            <span class="font-pixel font-bold uppercase">{{ t('nav.soundShort') }}</span>
          </button>

          <template v-if="!authStore.isAuthenticated">
            <RouterLink
              v-if="systemStore.capabilities.allowGuestJoin"
              to="/guest"
              class="gba-btn px-3 py-2"
              :class="isRouteActive('/guest') ? 'gba-btn-gold' : 'gba-btn-secondary'"
              @click="playNav"
            >
              <Users class="h-4 w-4 text-[#D97706]" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('nav.guest') }}</span>
            </RouterLink>
            <RouterLink
              v-if="systemStore.capabilities.registrationMode !== 'closed'"
              to="/register"
              class="gba-btn px-3 py-2"
              :class="isRouteActive('/register') ? 'gba-btn-primary' : 'gba-btn-secondary'"
              @click="playNav"
            >
              <UserPlus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('nav.register') }}</span>
            </RouterLink>
            <RouterLink
              to="/login"
              class="gba-btn gba-btn-primary px-3.5 py-2"
              @click="playNav"
            >
              <LogIn class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('nav.login') }}</span>
            </RouterLink>
          </template>

          <div v-else class="flex flex-wrap items-center gap-2">
            <span class="gba-badge bg-[#FEF3C7] px-3 py-1.5 text-sm text-[#1E293B]">
              <span class="font-sans font-bold">{{ authStore.user?.username || authStore.user?.guestName }}</span>
              <span class="font-pixel text-[#78350F]">({{ t(`nav.role.${authStore.user?.role ?? 'player'}`) }})</span>
            </span>
            <button
              type="button"
              class="gba-btn gba-btn-secondary px-3 py-2"
              @click="handleLogout"
            >
              <LogOut class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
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
