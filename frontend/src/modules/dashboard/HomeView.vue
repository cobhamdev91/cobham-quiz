<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Alert, Badge, EmptyState, PixelIcon, Skeleton } from '@cobham/ui-vue'
import { ArrowRight, Compass, KeyRound, Plus, Shield, Users, Wifi } from 'lucide-vue-next'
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
  { id: 'classic', badgeVariant: 'info', descKey: 'home.modes.classicDesc' },
  { id: 'practice', badgeVariant: 'primary', descKey: 'home.modes.practiceDesc' },
  { id: 'time_attack', badgeVariant: 'warn', descKey: 'home.modes.timeAttackDesc' },
  { id: 'survival', badgeVariant: 'danger', descKey: 'home.modes.survivalDesc' },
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
    <Alert v-if="showForbiddenBanner" tone="warn" class="text-sm font-medium">
      {{ t('home.forbiddenBanner') }}
    </Alert>

    <!-- Compact Gaming Hero -->
    <section class="cb-dialog p-6 sm:p-8">
      <div class="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
        <div class="max-w-2xl space-y-4">
          <Badge variant="warn">
            <PixelIcon name="star" :size="16" />
            <span>{{ t('home.heroBadge') }}</span>
          </Badge>

          <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-3xl">
            {{ t('home.cyberHeroTitle') }}
          </h1>
          <p class="text-sm leading-relaxed text-[var(--cb-muted)] sm:text-base">
            {{ t('home.cyberHeroSubtitle') }}
          </p>

          <div class="flex flex-wrap items-center gap-2.5 pt-1">
            <RouterLink :to="ROUTE_PATHS.EXPLORE" class="cb-btn cb-btn-info min-h-11" @click="playNav">
              <Compass class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.heroExploreCta') }}</span>
            </RouterLink>

            <RouterLink :to="ROUTE_PATHS.JOIN" class="cb-btn cb-btn-warn min-h-11" @click="playNav">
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
              <Shield class="h-4 w-4 text-[var(--cb-warn-fg)]" aria-hidden="true" />
              <span>{{ t('home.adminPanelBtn') }}</span>
            </RouterLink>
          </div>
        </div>

        <div v-if="systemStore.networkInfo" class="cb-panel-recessed w-full max-w-sm space-y-2.5 p-4 text-xs">
          <div class="flex items-center gap-2 font-extrabold text-[var(--cb-info-fg)]">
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
            class="cb-mono truncate border border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] px-3 py-1.5 font-bold text-[var(--cb-text)]"
          >
            {{ systemStore.networkInfo.joinBaseUrl }}
          </p>
          <Alert
            v-if="systemStore.networkInfo.needsHostIpConfirmation"
            tone="warn"
            class="text-xs font-medium"
          >
            {{ t('home.networkHostWarning') }}
          </Alert>
        </div>
      </div>
    </section>

    <!-- Featured Quizzes -->
    <section class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="scroll" :size="24" />
          <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
            {{ t('home.featuredTitle') }}
          </h2>
        </div>

        <RouterLink :to="ROUTE_PATHS.EXPLORE" class="cb-btn cb-btn-ghost min-h-10 text-xs" @click="playNav">
          <span>{{ t('home.heroExploreCta') }}</span>
          <ArrowRight class="h-3.5 w-3.5" aria-hidden="true" />
        </RouterLink>
      </div>

      <Alert v-if="!canPlaySolo" tone="warn" class="text-xs font-semibold">
        {{ soloDisabledNotice }}
      </Alert>

      <Alert v-if="noticeMessage" tone="success" class="text-sm font-medium">
        {{ noticeMessage }}
      </Alert>
      <Alert v-if="quizStore.errorMessage" tone="danger" class="text-sm font-medium">
        {{ quizStore.errorMessage }}
      </Alert>

      <div v-if="quizStore.loading" class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <div v-for="idx in 3" :key="idx" class="cb-panel space-y-3 p-4">
          <Skeleton width="35%" height="1rem" />
          <Skeleton width="90%" height="0.75rem" />
          <Skeleton width="70%" height="0.75rem" />
        </div>
      </div>

      <EmptyState
        v-else-if="featuredQuizzes.length === 0"
        :title="t('home.emptyCatalog')"
        description=""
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
        <PixelIcon name="book" :size="24" />
        <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
          {{ t('home.categoriesSectionTitle') }}
        </h2>
      </div>

      <div
        v-if="systemStore.categories.length === 0"
        class="cb-panel-recessed p-6 text-sm text-[var(--cb-muted)]"
      >
        {{ t('home.categoriesEmpty') }}
      </div>

      <div v-else class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <RouterLink
          v-for="cat in systemStore.categories"
          :key="cat.id"
          :to="`/explore?category=${encodeURIComponent(cat.slug)}`"
          class="cb-card block p-4"
          @click="playSelect"
        >
          <Badge variant="neutral" class="mb-2">{{ cat.slug }}</Badge>
          <h3 class="text-sm font-extrabold text-[var(--cb-text)]">{{ cat.name }}</h3>
          <p class="mt-1 line-clamp-2 text-xs text-[var(--cb-muted)]">{{ cat.description }}</p>
        </RouterLink>
      </div>
    </section>

    <!-- 4 Game Modes Showcase -->
    <section data-testid="modes-showcase" class="space-y-4">
      <div class="flex items-center gap-2.5">
        <PixelIcon name="trophy" :size="24" />
        <h2 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
          {{ t('home.modesTitle') }}
        </h2>
      </div>

      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div v-for="m in GAME_MODE_SHOWCASE" :key="m.id" class="cb-panel space-y-2 p-4">
          <Badge :variant="m.badgeVariant">{{ t(`game.mode.${m.id}.name`) }}</Badge>
          <p class="text-xs leading-relaxed text-[var(--cb-muted)]">{{ t(m.descKey) }}</p>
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
