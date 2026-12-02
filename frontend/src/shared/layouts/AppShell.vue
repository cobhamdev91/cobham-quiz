<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  BookOpen,
  Compass,
  FolderKanban,
  History,
  Home,
  KeyRound,
  LogIn,
  LogOut,
  Menu,
  Plus,
  Radio,
  Shield,
  UserPlus,
  Volume2,
  VolumeX,
  X,
} from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath, ROUTE_PATHS } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const systemStore = useSystemStore()
const { isMuted, toggleMute, playNav, playSelect } = useRetroSfx()

const mobileDrawerOpen = ref(false)
const quickRoomCode = ref('')

const isRegistered = computed(() => authStore.isAuthenticated && !authStore.isGuest)
const canCreateQuiz = computed(() => authStore.isAdmin || authStore.hasCapability('can_create_quiz'))
const hasWorkspaceLinks = computed(() => canCreateQuiz.value || isRegistered.value)
const identityLabel = computed(() => authStore.user?.username || authStore.user?.guestName || '')
const roleBadgeLabel = computed(() => (authStore.user ? t(`nav.role.${authStore.user.role}`) : ''))
const roleBadgeClass = computed(() => {
  if (authStore.isAdmin) return 'cb-badge-amber'
  if (authStore.hasCapability('can_create_quiz')) return 'cb-badge-cyan'
  if (authStore.isGuest) return 'cb-badge-neutral'
  return 'cb-badge-emerald'
})

function isActivePath(path: string): boolean {
  if (path === '/') {
    return route.path === '/'
  }
  return route.path === path || route.path.startsWith(`${path}/`)
}

function submitQuickJoin(): void {
  const cleaned = quickRoomCode.value.trim().toUpperCase()
  if (!cleaned) {
    return
  }
  playNav()
  mobileDrawerOpen.value = false
  quickRoomCode.value = ''
  void router.push(buildRoomPath(cleaned))
}

async function handleLogout(): Promise<void> {
  playSelect()
  mobileDrawerOpen.value = false
  await authStore.logout()
  await router.push(ROUTE_PATHS.HOME)
}
</script>

<template>
  <div class="cb-bg-grid flex min-h-screen flex-col text-[var(--cb-px-text)] md:h-screen md:overflow-hidden">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-cyan"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <!-- Compact Top Arcade Header (56px / <= 64px) -->
    <header class="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-3 border-b-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-3 sm:px-5">
      <div class="flex min-w-0 items-center gap-2.5">
        <button
          type="button"
          class="cb-btn cb-btn-ghost min-h-10 min-w-10 px-2 md:hidden"
          :aria-label="mobileDrawerOpen ? t('nav.closeMenu') : t('nav.openMenu')"
          :aria-expanded="mobileDrawerOpen"
          @click="mobileDrawerOpen = !mobileDrawerOpen"
        >
          <X v-if="mobileDrawerOpen" class="h-4 w-4" aria-hidden="true" />
          <Menu v-else class="h-4 w-4" aria-hidden="true" />
        </button>

        <RouterLink to="/" class="flex items-center gap-2 font-extrabold tracking-tight text-[var(--cb-px-text)]">
          <PixelIcon name="controller" size="sm" />
          <span class="truncate text-sm sm:text-base">{{ t('app.name') }}</span>
        </RouterLink>

        <span
          v-if="systemStore.networkInfo?.joinBaseUrl"
          class="cb-badge cb-badge-neutral hidden md:inline-flex"
        >
          {{ systemStore.networkInfo.joinBaseUrl }}
        </span>
      </div>

      <div class="flex items-center gap-2">
        <form
          data-testid="quick-join-submit"
          class="hidden items-center gap-1.5 sm:flex"
          @submit.prevent="submitQuickJoin"
        >
          <input
            v-model="quickRoomCode"
            data-testid="quick-join-input"
            type="text"
            maxlength="12"
            :aria-label="t('nav.quickJoinPlaceholder')"
            :placeholder="t('nav.quickJoinPlaceholder')"
            class="cb-input cb-hud h-9 min-h-9 w-28 uppercase"
          />
          <button type="submit" class="cb-btn cb-btn-cyan h-9 min-h-9 px-3 text-xs">
            {{ t('nav.quickJoinSubmit') }}
          </button>
        </form>

        <button
          type="button"
          data-testid="sfx-toggle"
          :aria-pressed="!isMuted"
          :aria-label="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
          :data-sfx-state="isMuted ? 'muted' : 'active'"
          class="cb-btn h-9 min-h-9 px-2.5 text-xs"
          :class="isMuted ? 'cb-btn-ghost' : 'cb-btn-amber'"
          @click="toggleMute"
        >
          <VolumeX v-if="isMuted" class="h-4 w-4" aria-hidden="true" />
          <Volume2 v-else class="h-4 w-4" aria-hidden="true" />
          <span class="cb-hud hidden sm:inline">{{ t('nav.soundShort') }}</span>
        </button>

        <RouterLink
          v-if="!authStore.isAuthenticated"
          to="/login"
          class="cb-btn cb-btn-primary h-9 min-h-9 px-3 text-xs"
        >
          <LogIn class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('nav.login') }}</span>
        </RouterLink>
      </div>
    </header>

    <!-- Mobile Navigation Slide Drawer -->
    <div
      v-if="mobileDrawerOpen"
      class="fixed inset-x-0 bottom-14 top-14 z-40 overflow-y-auto border-b-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] p-4 md:hidden"
    >
      <form class="mb-4 flex gap-2" @submit.prevent="submitQuickJoin">
        <input
          v-model="quickRoomCode"
          type="text"
          maxlength="12"
          :placeholder="t('nav.quickJoinPlaceholder')"
          class="cb-input cb-hud uppercase"
        />
        <button type="submit" class="cb-btn cb-btn-cyan shrink-0">
          {{ t('nav.quickJoinSubmit') }}
        </button>
      </form>

      <nav class="space-y-1.5" :aria-label="t('app.name')">
        <RouterLink to="/" class="cb-btn w-full justify-start" :class="isActivePath('/') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Home class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.home') }}</span>
        </RouterLink>
        <RouterLink to="/explore" class="cb-btn w-full justify-start" :class="isActivePath('/explore') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Compass class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.explore') }}</span>
        </RouterLink>
        <RouterLink to="/rooms" class="cb-btn w-full justify-start" :class="isActivePath('/rooms') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Radio class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.rooms') }}</span>
        </RouterLink>
        <RouterLink to="/join" class="cb-btn w-full justify-start" :class="isActivePath('/join') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <KeyRound class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.join') }}</span>
        </RouterLink>
        <RouterLink v-if="canCreateQuiz" to="/library" class="cb-btn w-full justify-start" :class="isActivePath('/library') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <FolderKanban class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.library') }}</span>
        </RouterLink>
        <RouterLink v-if="isRegistered" to="/history" class="cb-btn w-full justify-start" :class="isActivePath('/history') ? 'cb-btn-cyan' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <History class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.history') }}</span>
        </RouterLink>
        <RouterLink v-if="authStore.isAdmin" to="/admin" class="cb-btn w-full justify-start" :class="isActivePath('/admin') ? 'cb-btn-amber' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Shield class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.admin') }}</span>
        </RouterLink>
      </nav>
    </div>

    <div class="flex min-h-0 flex-1 md:overflow-hidden">
      <!-- Desktop Left Cyber Rail (232px) -->
      <aside
        data-testid="cyber-sidebar"
        class="hidden w-[232px] shrink-0 flex-col justify-between border-r-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] md:flex md:h-full md:overflow-hidden"
      >
        <div
          data-testid="sidebar-nav-scroll"
          class="min-h-0 flex-1 space-y-5 overflow-y-auto p-3"
        >
          <div class="space-y-1">
            <p class="cb-hud px-2 text-[11px] font-bold tracking-wider text-[var(--cb-px-dim)]">
              {{ t('nav.section.discover') }}
            </p>
            <RouterLink to="/" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/') ? 'cb-btn-cyan' : 'cb-btn-ghost'">
              <Home class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.home') }}</span>
            </RouterLink>
            <RouterLink to="/explore" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/explore') ? 'cb-btn-cyan' : 'cb-btn-ghost'">
              <Compass class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.explore') }}</span>
            </RouterLink>
            <RouterLink to="/rooms" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/rooms') ? 'cb-btn-cyan' : 'cb-btn-ghost'">
              <Radio class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.rooms') }}</span>
            </RouterLink>
            <RouterLink to="/join" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/join') ? 'cb-btn-cyan' : 'cb-btn-ghost'">
              <KeyRound class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.join') }}</span>
            </RouterLink>
          </div>

          <div v-if="hasWorkspaceLinks" class="space-y-1">
            <p class="cb-hud px-2 text-[11px] font-bold tracking-wider text-[var(--cb-px-dim)]">
              {{ t('nav.section.workspace') }}
            </p>
            <RouterLink
              v-if="canCreateQuiz"
              to="/quizzes/new"
              class="cb-btn cb-btn-primary w-full justify-start text-xs"
            >
              <Plus class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.createQuiz') }}</span>
            </RouterLink>
            <RouterLink
              v-if="canCreateQuiz"
              to="/library"
              class="cb-btn w-full justify-start text-xs"
              :class="isActivePath('/library') ? 'cb-btn-cyan' : 'cb-btn-ghost'"
            >
              <BookOpen class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.library') }}</span>
            </RouterLink>
            <RouterLink
              v-if="isRegistered"
              to="/history"
              class="cb-btn w-full justify-start text-xs"
              :class="isActivePath('/history') ? 'cb-btn-cyan' : 'cb-btn-ghost'"
            >
              <History class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.history') }}</span>
            </RouterLink>
          </div>

          <div v-if="authStore.isAdmin" class="space-y-1">
            <p class="cb-hud px-2 text-[11px] font-bold tracking-wider text-[var(--cb-px-dim)]">
              {{ t('nav.section.admin') }}
            </p>
            <RouterLink
              to="/admin"
              class="cb-btn w-full justify-start text-xs"
              :class="isActivePath('/admin') ? 'cb-btn-amber' : 'cb-btn-ghost'"
            >
              <Shield class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.admin') }}</span>
            </RouterLink>
          </div>
        </div>

        <div class="shrink-0 border-t-2 border-[var(--cb-px-border-steel)] p-3">
          <div class="cb-panel-muted space-y-2.5 p-3">
            <template v-if="authStore.isAuthenticated && authStore.user">
              <div class="space-y-1">
                <p class="truncate text-xs font-extrabold text-[var(--cb-px-text)]">{{ identityLabel }}</p>
                <span class="cb-badge" :class="roleBadgeClass">{{ roleBadgeLabel }}</span>
              </div>
              <button
                type="button"
                class="cb-btn cb-btn-danger min-h-9 w-full justify-center text-xs"
                @click="handleLogout"
              >
                <LogOut class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('nav.logout') }}</span>
              </button>
            </template>

            <template v-else>
              <RouterLink to="/register" class="cb-btn cb-btn-secondary min-h-9 w-full text-xs">
                <UserPlus class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('nav.register') }}</span>
              </RouterLink>
              <RouterLink to="/guest" class="cb-btn cb-btn-ghost min-h-9 w-full text-xs">
                <KeyRound class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('nav.guest') }}</span>
              </RouterLink>
            </template>
          </div>
        </div>
      </aside>

      <main
        id="main-content"
        class="min-h-0 min-w-0 flex-1 px-4 py-5 pb-20 sm:px-6 md:overflow-y-auto md:px-8 md:pb-8"
      >
        <div class="mx-auto max-w-6xl">
          <slot />
        </div>
      </main>
    </div>

    <!-- Mobile Bottom Bar (<= 56px height, max 4 actions) -->
    <nav
      data-testid="mobile-bottom-nav"
      class="fixed inset-x-0 bottom-0 z-30 flex h-14 items-center justify-around border-t-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] md:hidden"
      :aria-label="t('app.name')"
    >
      <RouterLink
        to="/"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/') ? 'text-[var(--cb-px-cyan)]' : 'text-[var(--cb-px-muted)]'"
      >
        <Home class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.home') }}</span>
      </RouterLink>
      <RouterLink
        to="/explore"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/explore') ? 'text-[var(--cb-px-cyan)]' : 'text-[var(--cb-px-muted)]'"
      >
        <Compass class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.exploreShort') }}</span>
      </RouterLink>
      <RouterLink
        to="/join"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/join') ? 'text-[var(--cb-px-cyan)]' : 'text-[var(--cb-px-muted)]'"
      >
        <KeyRound class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.joinShort') }}</span>
      </RouterLink>
      <RouterLink
        :to="canCreateQuiz ? '/library' : '/rooms'"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath(canCreateQuiz ? '/library' : '/rooms') ? 'text-[var(--cb-px-cyan)]' : 'text-[var(--cb-px-muted)]'"
      >
        <FolderKanban v-if="canCreateQuiz" class="h-4 w-4" aria-hidden="true" />
        <Radio v-else class="h-4 w-4" aria-hidden="true" />
        <span>{{ canCreateQuiz ? t('nav.library') : t('nav.rooms') }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
