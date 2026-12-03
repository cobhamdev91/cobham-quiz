<script setup lang="ts">
import { computed, inject, ref } from 'vue'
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
import { Badge, Button, Input, PixelIcon, Select, THEME_CTX_KEY } from '@cobham/ui-vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath, ROUTE_PATHS } from '@/shared/constants/routes'
import { getThemePresetLabelKey, QUIZ_THEME_OPTIONS } from '@/shared/constants/theme'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const systemStore = useSystemStore()
const themeCtx = inject(THEME_CTX_KEY, null)
const { isMuted, toggleMute, playNav, playSelect } = useRetroSfx()

const mobileDrawerOpen = ref(false)
const quickRoomCode = ref('')

const isRegistered = computed(() => authStore.isAuthenticated && !authStore.isGuest)
const canCreateQuiz = computed(() => authStore.isAdmin || authStore.hasCapability('can_create_quiz'))
const hasWorkspaceLinks = computed(() => canCreateQuiz.value || isRegistered.value)
const identityLabel = computed(() => authStore.user?.username || authStore.user?.guestName || '')
const roleBadgeLabel = computed(() => (authStore.user ? t(`nav.role.${authStore.user.role}`) : ''))
const roleBadgeVariant = computed<'warn' | 'info' | 'neutral' | 'primary'>(() => {
  if (authStore.isAdmin) return 'warn'
  if (authStore.hasCapability('can_create_quiz')) return 'info'
  if (authStore.isGuest) return 'neutral'
  return 'primary'
})
const themeOptions = computed(() =>
  QUIZ_THEME_OPTIONS.map((opt) => ({
    value: opt.value,
    label: t(getThemePresetLabelKey(opt.value)),
  })),
)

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
  <div class="cb-stage flex min-h-screen flex-col text-[var(--cb-text)] md:h-screen md:overflow-hidden">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-info"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <!-- Compact Top Arcade Header (56px / <= 64px) -->
    <header class="sticky top-0 z-30 flex h-14 shrink-0 items-center justify-between gap-3 border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] px-3 sm:px-5">
      <div class="flex min-w-0 items-center gap-2.5">
        <Button
          variant="ghost"
          size="sm"
          class="min-h-10 min-w-10 px-2 md:hidden"
          :aria-label="mobileDrawerOpen ? t('nav.closeMenu') : t('nav.openMenu')"
          :aria-expanded="mobileDrawerOpen"
          @click="mobileDrawerOpen = !mobileDrawerOpen"
        >
          <X v-if="mobileDrawerOpen" class="h-4 w-4" aria-hidden="true" />
          <Menu v-else class="h-4 w-4" aria-hidden="true" />
        </Button>

        <RouterLink to="/" class="flex items-center gap-2 font-extrabold tracking-tight text-[var(--cb-text)]">
          <PixelIcon name="controller" :size="16" />
          <span class="truncate text-sm sm:text-base">{{ t('app.name') }}</span>
        </RouterLink>

        <Badge
          v-if="systemStore.networkInfo?.joinBaseUrl"
          variant="neutral"
          class="hidden md:inline-flex"
        >
          {{ systemStore.networkInfo.joinBaseUrl }}
        </Badge>
      </div>

      <div class="flex items-center gap-2">
        <form
          data-testid="quick-join-submit"
          class="hidden items-center gap-1.5 sm:flex"
          @submit.prevent="submitQuickJoin"
        >
          <Input
            v-model="quickRoomCode"
            data-testid="quick-join-input"
            type="text"
            maxlength="12"
            mono
            :aria-label="t('nav.quickJoinPlaceholder')"
            :placeholder="t('nav.quickJoinPlaceholder')"
            class="h-9 min-h-9 w-28 uppercase"
          />
          <Button type="submit" variant="info" size="sm" class="h-9 min-h-9 px-3 text-xs">
            {{ t('nav.quickJoinSubmit') }}
          </Button>
        </form>

        <div v-if="themeCtx" role="group" :aria-label="t('theme.label')" class="hidden md:block">
          <Select
            data-testid="theme-preset-select"
            :model-value="themeCtx.state.value.theme"
            :options="themeOptions"
            :title="t('theme.label')"
            class="w-36"
            @update:model-value="(val) => themeCtx?.setTheme(val)"
          />
        </div>

        <Button
          data-testid="sfx-toggle"
          :variant="isMuted ? 'ghost' : 'warn'"
          size="sm"
          :aria-pressed="!isMuted"
          :aria-label="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
          :data-sfx-state="isMuted ? 'muted' : 'active'"
          class="h-9 min-h-9 px-2.5 text-xs"
          @click="toggleMute"
        >
          <VolumeX v-if="isMuted" class="h-4 w-4" aria-hidden="true" />
          <Volume2 v-else class="h-4 w-4" aria-hidden="true" />
          <span class="cb-mono hidden sm:inline">{{ t('nav.soundShort') }}</span>
        </Button>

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
      class="cb-scroll fixed inset-x-0 bottom-14 top-14 z-40 overflow-y-auto border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] p-4 md:hidden"
    >
      <form class="mb-4 flex gap-2" @submit.prevent="submitQuickJoin">
        <Input
          v-model="quickRoomCode"
          type="text"
          maxlength="12"
          mono
          :placeholder="t('nav.quickJoinPlaceholder')"
          class="uppercase"
        />
        <Button type="submit" variant="info" class="shrink-0">
          {{ t('nav.quickJoinSubmit') }}
        </Button>
      </form>

      <nav class="space-y-1.5" :aria-label="t('app.name')">
        <RouterLink to="/" class="cb-btn w-full justify-start" :class="isActivePath('/') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Home class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.home') }}</span>
        </RouterLink>
        <RouterLink to="/explore" class="cb-btn w-full justify-start" :class="isActivePath('/explore') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Compass class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.explore') }}</span>
        </RouterLink>
        <RouterLink to="/rooms" class="cb-btn w-full justify-start" :class="isActivePath('/rooms') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Radio class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.rooms') }}</span>
        </RouterLink>
        <RouterLink to="/join" class="cb-btn w-full justify-start" :class="isActivePath('/join') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <KeyRound class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.join') }}</span>
        </RouterLink>
        <RouterLink v-if="canCreateQuiz" to="/library" class="cb-btn w-full justify-start" :class="isActivePath('/library') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <FolderKanban class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.library') }}</span>
        </RouterLink>
        <RouterLink v-if="isRegistered" to="/history" class="cb-btn w-full justify-start" :class="isActivePath('/history') ? 'cb-btn-info' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <History class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.history') }}</span>
        </RouterLink>
        <RouterLink v-if="authStore.isAdmin" to="/admin" class="cb-btn w-full justify-start" :class="isActivePath('/admin') ? 'cb-btn-warn' : 'cb-btn-ghost'" @click="mobileDrawerOpen = false">
          <Shield class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.admin') }}</span>
        </RouterLink>
      </nav>

      <div v-if="themeCtx" class="mt-4 border-t-2 border-[var(--cb-border-steel)] pt-3">
        <p class="mb-1.5 text-xs font-bold text-[var(--cb-muted)]">{{ t('theme.label') }}</p>
        <Select
          data-testid="mobile-theme-preset-select"
          :model-value="themeCtx.state.value.theme"
          :options="themeOptions"
          class="w-full"
          @update:model-value="(val) => themeCtx?.setTheme(val)"
        />
      </div>
    </div>

    <div class="flex min-h-0 flex-1 md:overflow-hidden">
      <!-- Desktop Left Cyber Rail (232px) -->
      <aside
        data-testid="cyber-sidebar"
        class="hidden w-[232px] shrink-0 flex-col justify-between border-r-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] md:flex md:h-full md:overflow-hidden"
      >
        <div
          data-testid="sidebar-nav-scroll"
          class="cb-scroll min-h-0 flex-1 space-y-5 overflow-y-auto p-3"
        >
          <div class="space-y-1">
            <p class="cb-mono px-2 text-[11px] font-bold tracking-wider text-[var(--cb-dim)]">
              {{ t('nav.section.discover') }}
            </p>
            <RouterLink to="/" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/') ? 'cb-btn-info' : 'cb-btn-ghost'">
              <Home class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.home') }}</span>
            </RouterLink>
            <RouterLink to="/explore" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/explore') ? 'cb-btn-info' : 'cb-btn-ghost'">
              <Compass class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.explore') }}</span>
            </RouterLink>
            <RouterLink to="/rooms" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/rooms') ? 'cb-btn-info' : 'cb-btn-ghost'">
              <Radio class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.rooms') }}</span>
            </RouterLink>
            <RouterLink to="/join" class="cb-btn w-full justify-start text-xs" :class="isActivePath('/join') ? 'cb-btn-info' : 'cb-btn-ghost'">
              <KeyRound class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.join') }}</span>
            </RouterLink>
          </div>

          <div v-if="hasWorkspaceLinks" class="space-y-1">
            <p class="cb-mono px-2 text-[11px] font-bold tracking-wider text-[var(--cb-dim)]">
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
              :class="isActivePath('/library') ? 'cb-btn-info' : 'cb-btn-ghost'"
            >
              <BookOpen class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.library') }}</span>
            </RouterLink>
            <RouterLink
              v-if="isRegistered"
              to="/history"
              class="cb-btn w-full justify-start text-xs"
              :class="isActivePath('/history') ? 'cb-btn-info' : 'cb-btn-ghost'"
            >
              <History class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.history') }}</span>
            </RouterLink>
          </div>

          <div v-if="authStore.isAdmin" class="space-y-1">
            <p class="cb-mono px-2 text-[11px] font-bold tracking-wider text-[var(--cb-dim)]">
              {{ t('nav.section.admin') }}
            </p>
            <RouterLink
              to="/admin"
              class="cb-btn w-full justify-start text-xs"
              :class="isActivePath('/admin') ? 'cb-btn-warn' : 'cb-btn-ghost'"
            >
              <Shield class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.admin') }}</span>
            </RouterLink>
          </div>
        </div>

        <div class="shrink-0 border-t-2 border-[var(--cb-border-steel)] p-3">
          <div class="cb-panel-recessed space-y-2.5 p-3">
            <template v-if="authStore.isAuthenticated && authStore.user">
              <div class="space-y-1">
                <p class="truncate text-xs font-extrabold text-[var(--cb-text)]">{{ identityLabel }}</p>
                <Badge :variant="roleBadgeVariant">{{ roleBadgeLabel }}</Badge>
              </div>
              <Button
                variant="danger"
                size="sm"
                block
                class="min-h-9 text-xs"
                @click="handleLogout"
              >
                <LogOut class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('nav.logout') }}</span>
              </Button>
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
        class="cb-scroll min-h-0 min-w-0 flex-1 px-4 py-5 pb-20 sm:px-6 md:overflow-y-auto md:px-8 md:pb-8"
      >
        <div class="mx-auto max-w-6xl">
          <slot />
        </div>
      </main>
    </div>

    <!-- Mobile Bottom Bar (<= 56px height, max 4 actions) -->
    <nav
      data-testid="mobile-bottom-nav"
      class="fixed inset-x-0 bottom-0 z-30 flex h-14 items-center justify-around border-t-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] md:hidden"
      :aria-label="t('app.name')"
    >
      <RouterLink
        to="/"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/') ? 'text-[var(--cb-info-fg)]' : 'text-[var(--cb-muted)]'"
      >
        <Home class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.home') }}</span>
      </RouterLink>
      <RouterLink
        to="/explore"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/explore') ? 'text-[var(--cb-info-fg)]' : 'text-[var(--cb-muted)]'"
      >
        <Compass class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.exploreShort') }}</span>
      </RouterLink>
      <RouterLink
        to="/join"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath('/join') ? 'text-[var(--cb-info-fg)]' : 'text-[var(--cb-muted)]'"
      >
        <KeyRound class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('nav.joinShort') }}</span>
      </RouterLink>
      <RouterLink
        :to="canCreateQuiz ? '/library' : '/rooms'"
        class="flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-bold"
        :class="isActivePath(canCreateQuiz ? '/library' : '/rooms') ? 'text-[var(--cb-info-fg)]' : 'text-[var(--cb-muted)]'"
      >
        <FolderKanban v-if="canCreateQuiz" class="h-4 w-4" aria-hidden="true" />
        <Radio v-else class="h-4 w-4" aria-hidden="true" />
        <span>{{ canCreateQuiz ? t('nav.library') : t('nav.rooms') }}</span>
      </RouterLink>
    </nav>
  </div>
</template>
