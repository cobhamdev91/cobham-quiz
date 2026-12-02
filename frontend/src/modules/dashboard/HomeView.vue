<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { AlertTriangle, ArrowRight, Compass, KeyRound, Lock, Plus, Shield, Users, Wifi } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberEmptyState from '@/shared/components/CyberEmptyState.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import QuizCard from '@/shared/components/QuizCard.vue'
import HostRoomModal from '@/shared/components/room/HostRoomModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizPermissions } from '@/shared/composables/useQuizPermissions'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { QuizSummary } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const systemStore = useSystemStore()
const quizStore = useQuizStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const {
  canCreateQuiz,
  canHostRoom,
  canPlaySolo,
  soloDisabledNotice,
  canEditQuiz,
  canDuplicateQuiz,
  isPlayableQuiz,
} = useQuizPermissions()

const cloningId = ref<string | null>(null)
const noticeMessage = ref<string | null>(null)
const hostModalQuiz = ref<QuizSummary | null>(null)

const showForbiddenBanner = computed(() => route.query.error === 'forbidden')
const featuredQuizzes = computed(() => quizStore.quizzes.slice(0, 6))

const GAME_MODE_SHOWCASE = [
  { id: 'classic', badgeClass: 'cb-badge-cyan', descKey: 'home.modes.classicDesc' },
  { id: 'practice', badgeClass: 'cb-badge-emerald', descKey: 'home.modes.practiceDesc' },
  { id: 'time_attack', badgeClass: 'cb-badge-amber', descKey: 'home.modes.timeAttackDesc' },
  { id: 'survival', badgeClass: 'cb-badge-crimson', descKey: 'home.modes.survivalDesc' },
] as const

async function loadFeatured(): Promise<void> {
  try {
    await quizStore.fetchQuizzes({ limit: 6 })
  } catch {
    // Error handled inside quizStore.errorMessage
  }
}

async function handleDuplicate(quiz: QuizSummary): Promise<void> {
  cloningId.value = quiz.id
  noticeMessage.value = null
  try {
    const cloned = await quizStore.duplicateQuiz(quiz.id)
    noticeMessage.value = t('home.cloneSuccess')
    playSuccess()
    await router.push(`/quizzes/${cloned.id}/edit`)
  } catch {
    playError()
  } finally {
    cloningId.value = null
  }
}

async function handleRoomCreated(code: string): Promise<void> {
  hostModalQuiz.value = null
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

onMounted(() => {
  void loadFeatured()
})
</script>

<template>
  <div class="space-y-8">
    <div
      v-if="showForbiddenBanner"
      role="alert"
      class="cb-alert-warn flex items-center gap-2.5 px-4 py-3 text-sm font-medium"
    >
      <Lock class="h-4 w-4 shrink-0" :stroke-width="2.25" aria-hidden="true" />
      <span>{{ t('home.forbiddenBanner') }}</span>
    </div>

    <!-- Compact Gaming Hero -->
    <section class="cb-dialog p-6 sm:p-8">
      <div class="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
        <div class="max-w-2xl space-y-4">
          <span class="cb-badge cb-badge-amber">
            <PixelIcon name="star" size="sm" />
            <span>{{ t('home.heroBadge') }}</span>
          </span>

          <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
            {{ t('home.cyberHeroTitle') }}
          </h1>
          <p class="text-sm leading-relaxed text-[var(--cb-px-muted)] sm:text-base">
            {{ t('home.cyberHeroSubtitle') }}
          </p>

          <div class="flex flex-wrap items-center gap-2.5 pt-1">
            <RouterLink :to="ROUTE_PATHS.EXPLORE" class="cb-btn cb-btn-cyan min-h-11" @click="playNav">
              <Compass class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.heroExploreCta') }}</span>
            </RouterLink>

            <RouterLink :to="ROUTE_PATHS.JOIN" class="cb-btn cb-btn-amber min-h-11" @click="playNav">
              <KeyRound class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.heroJoinCta') }}</span>
            </RouterLink>

            <RouterLink
              v-if="canCreateQuiz"
              :to="ROUTE_PATHS.QUIZ_NEW"
              class="cb-btn cb-btn-primary min-h-11"
              @click="playNav"
            >
              <Plus class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.heroCreateCta') }}</span>
            </RouterLink>

            <RouterLink
              v-if="systemStore.capabilities.allowGuestJoin && !authStore.isAuthenticated"
              :to="ROUTE_PATHS.GUEST"
              class="cb-btn cb-btn-secondary min-h-11"
              @click="playNav"
            >
              <Users class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('nav.guest') }}</span>
            </RouterLink>

            <RouterLink
              v-if="authStore.isAdmin"
              :to="ROUTE_PATHS.ADMIN"
              class="cb-btn cb-btn-secondary min-h-11"
              @click="playNav"
            >
              <Shield class="h-4 w-4 text-[var(--cb-px-amber)]" aria-hidden="true" />
              <span>{{ t('home.adminPanelBtn') }}</span>
            </RouterLink>
          </div>
        </div>

        <div v-if="systemStore.networkInfo" class="cb-panel-muted w-full max-w-sm space-y-2.5 p-4 text-xs">
          <div class="flex items-center gap-2 font-extrabold text-[var(--cb-px-cyan)]">
            <Wifi class="h-4 w-4 shrink-0" :stroke-width="2.25" aria-hidden="true" />
            <span>
              {{
                systemStore.networkInfo.networkMode === 'public'
                  ? t('home.networkBadgePublic')
                  : systemStore.networkInfo.networkMode === 'hybrid'
                    ? t('home.networkBadgeHybrid')
                    : t('home.networkBadgeLan')
              }}
            </span>
          </div>
          <p
            v-if="systemStore.networkInfo.joinBaseUrl"
            class="cb-hud truncate border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-3 py-1.5 font-bold text-[var(--cb-px-text)]"
          >
            {{ systemStore.networkInfo.joinBaseUrl }}
          </p>
          <p
            v-if="systemStore.networkInfo.needsHostIpConfirmation"
            class="cb-alert-warn flex items-start gap-2 p-2.5 text-xs font-medium"
          >
            <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('home.networkHostWarning') }}</span>
          </p>
        </div>
      </div>
    </section>

    <!-- Featured Quizzes -->
    <section class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="scroll" size="md" />
          <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)]">
            {{ t('home.featuredTitle') }}
          </h2>
        </div>

        <RouterLink :to="ROUTE_PATHS.EXPLORE" class="cb-btn cb-btn-ghost min-h-10 text-xs" @click="playNav">
          <span>{{ t('home.heroExploreCta') }}</span>
          <ArrowRight class="h-3.5 w-3.5" aria-hidden="true" />
        </RouterLink>
      </div>

      <div v-if="!canPlaySolo" class="cb-alert-warn flex items-center gap-2 px-4 py-2.5 text-xs font-semibold">
        <Lock class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        <span>{{ soloDisabledNotice }}</span>
      </div>

      <div v-if="noticeMessage" role="status" class="cb-alert-success px-4 py-3 text-sm font-medium">
        {{ noticeMessage }}
      </div>
      <div v-if="quizStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
        {{ quizStore.errorMessage }}
      </div>

      <div v-if="quizStore.loading" class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <CyberSkeleton v-for="idx in 3" :key="idx" :rows="3" />
      </div>

      <CyberEmptyState
        v-else-if="featuredQuizzes.length === 0"
        :title="t('home.emptyCatalog')"
        icon="scroll"
      />

      <div v-else class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <QuizCard
          v-for="quiz in featuredQuizzes"
          :key="quiz.id"
          :quiz="quiz"
          :can-play="canPlaySolo && isPlayableQuiz(quiz)"
          :can-host="canHostRoom && isPlayableQuiz(quiz)"
          :can-edit="canCreateQuiz && canEditQuiz(quiz)"
          :can-duplicate="canDuplicateQuiz(quiz)"
          :cloning="cloningId === quiz.id"
          @host="playSelect(); hostModalQuiz = $event"
          @duplicate="handleDuplicate"
        />
      </div>
    </section>

    <!-- Popular Categories -->
    <section class="space-y-4">
      <div class="flex items-center gap-2.5">
        <PixelIcon name="book" size="md" />
        <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)]">
          {{ t('home.categoriesSectionTitle') }}
        </h2>
      </div>

      <div
        v-if="systemStore.categories.length === 0"
        class="cb-panel-muted p-6 text-sm text-[var(--cb-px-muted)]"
      >
        {{ t('home.categoriesEmpty') }}
      </div>

      <div v-else class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <RouterLink
          v-for="cat in systemStore.categories"
          :key="cat.id"
          :to="`/explore?category=${encodeURIComponent(cat.slug)}`"
          class="cb-card p-4"
          @click="playSelect"
        >
          <span class="cb-badge cb-badge-neutral mb-2">{{ cat.slug }}</span>
          <h3 class="text-sm font-extrabold text-[var(--cb-px-text)]">{{ cat.name }}</h3>
          <p class="mt-1 line-clamp-2 text-xs text-[var(--cb-px-muted)]">{{ cat.description }}</p>
        </RouterLink>
      </div>
    </section>

    <!-- 4 Game Modes Showcase -->
    <section data-testid="modes-showcase" class="space-y-4">
      <div class="flex items-center gap-2.5">
        <PixelIcon name="trophy" size="md" />
        <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)]">
          {{ t('home.modesTitle') }}
        </h2>
      </div>

      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div v-for="m in GAME_MODE_SHOWCASE" :key="m.id" class="cb-panel space-y-2 p-4">
          <span class="cb-badge" :class="m.badgeClass">{{ t(`game.mode.${m.id}.name`) }}</span>
          <p class="text-xs leading-relaxed text-[var(--cb-px-muted)]">{{ t(m.descKey) }}</p>
        </div>
      </div>
    </section>

    <HostRoomModal
      :open="Boolean(hostModalQuiz)"
      :quiz="hostModalQuiz"
      @close="hostModalQuiz = null"
      @created="handleRoomCreated"
    />
  </div>
</template>
