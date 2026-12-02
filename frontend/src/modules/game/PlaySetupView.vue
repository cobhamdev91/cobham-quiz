<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Lock, Play, Sliders } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import type { PixelIconName } from '@/shared/components/pixelIcons'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizPermissions } from '@/shared/composables/useQuizPermissions'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { GameModeDescriptor, GameModeId, ReviewFilter, SessionRules } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const quizStore = useQuizStore()
const gameStore = useGameStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const { isRegisteredUser, canPlaySolo, soloDisabledNotice } = useQuizPermissions()

const quizId = computed(() => String(route.params.quizId ?? ''))

const selectedMode = ref<GameModeId>('classic')
const displayName = ref('')
const selectedTopicIds = ref<string[]>([])
const appliedDefaultsNotice = ref(false)
const rulesForm = reactive<SessionRules>({
  questionLimit: 0,
  reviewFilter: 'all',
  navigationMode: 'sequential_locked',
  allowAnswerChange: false,
  revealTiming: 'immediate',
  maxLives: 0,
  shuffleQuestions: false,
  shuffleOptions: true,
  questionTimeLimitSec: 0,
  globalTimeLimitSec: 180,
  speedBonusEnabled: true,
  speedBonusMax: 50,
  streakBonusEnabled: true,
  streakStepBonus: 10,
  streakMaxCap: 5,
  difficultyMultiplier: true,
  negativePenalty: 0,
  minScore: 0,
  immediateFeedback: true,
  allowPause: true,
  allowSkip: true,
})

const currentDescriptor = computed<GameModeDescriptor | null>(
  () => gameStore.modes.find((m) => m.id === selectedMode.value) ?? gameStore.modes[0] ?? null,
)

const hasQuizDefaultRules = computed(() => {
  const def = quizStore.currentPublicQuiz?.defaultRules
  return Boolean(def && typeof def === 'object' && Object.keys(def).length > 0)
})

function applyModeDefaults(modeId: GameModeId): void {
  const desc = gameStore.modes.find((m) => m.id === modeId)
  if (!desc) {
    return
  }
  appliedDefaultsNotice.value = false
  const d = desc.defaultRules
  rulesForm.questionLimit = d.questionLimit
  rulesForm.reviewFilter = 'all'
  rulesForm.navigationMode = d.navigationMode ?? 'sequential_locked'
  rulesForm.allowAnswerChange = Boolean(d.allowAnswerChange)
  rulesForm.revealTiming = d.revealTiming ?? (d.immediateFeedback ? 'immediate' : 'on_game_end')
  rulesForm.maxLives = d.maxLives ?? 0
  rulesForm.shuffleQuestions = d.shuffleQuestions
  rulesForm.shuffleOptions = d.shuffleOptions
  rulesForm.questionTimeLimitSec = d.questionTimeLimitSec
  rulesForm.globalTimeLimitSec = d.globalTimeLimitSec > 0 ? d.globalTimeLimitSec : 180
  rulesForm.speedBonusEnabled = d.speedBonusEnabled
  rulesForm.speedBonusMax = d.speedBonusMax
  rulesForm.streakBonusEnabled = d.streakBonusEnabled
  rulesForm.streakStepBonus = d.streakStepBonus
  rulesForm.streakMaxCap = d.streakMaxCap
  rulesForm.difficultyMultiplier = d.difficultyMultiplier
  rulesForm.negativePenalty = d.negativePenalty
  rulesForm.minScore = d.minScore
  rulesForm.immediateFeedback = d.immediateFeedback
  rulesForm.allowPause = d.allowPause
  rulesForm.allowSkip = d.allowSkip
}

function applyQuizDefaultPreset(): void {
  const def = quizStore.currentPublicQuiz?.defaultRules
  if (!def || typeof def !== 'object') {
    return
  }
  playSelect()
  const rawMode = typeof def.mode === 'string' ? def.mode : ''
  if (rawMode && gameStore.modes.some((m) => m.id === rawMode)) {
    selectedMode.value = rawMode
    applyModeDefaults(rawMode)
  }
  if (typeof def.navigationMode === 'string' && (def.navigationMode === 'free_sheet' || def.navigationMode === 'sequential_locked')) {
    rulesForm.navigationMode = def.navigationMode
  }
  if (typeof def.allowAnswerChange === 'boolean') {
    rulesForm.allowAnswerChange = def.allowAnswerChange
  }
  if (typeof def.maxLives === 'number') {
    rulesForm.maxLives = Math.max(0, Math.min(10, def.maxLives))
  }
  if (typeof def.questionLimit === 'number') {
    rulesForm.questionLimit = Math.max(0, Math.min(200, def.questionLimit))
  }
  if (typeof def.globalTimeLimitSec === 'number' && def.globalTimeLimitSec > 0) {
    rulesForm.globalTimeLimitSec = def.globalTimeLimitSec
  }
  if (typeof def.questionTimeLimitSec === 'number') {
    rulesForm.questionTimeLimitSec = def.questionTimeLimitSec
  }
  if (typeof def.shuffleQuestions === 'boolean') {
    rulesForm.shuffleQuestions = def.shuffleQuestions
  }
  if (typeof def.shuffleOptions === 'boolean') {
    rulesForm.shuffleOptions = def.shuffleOptions
  }
  if (typeof def.immediateFeedback === 'boolean') {
    rulesForm.immediateFeedback = def.immediateFeedback
    rulesForm.revealTiming = def.immediateFeedback ? 'immediate' : 'on_game_end'
  }
  if (rulesForm.navigationMode === 'free_sheet') {
    rulesForm.maxLives = 0
    rulesForm.questionTimeLimitSec = 0
  }
  if (rulesForm.allowAnswerChange && rulesForm.immediateFeedback) {
    rulesForm.immediateFeedback = false
    rulesForm.revealTiming = 'on_game_end'
  }
  appliedDefaultsNotice.value = true
}

function selectMode(modeId: GameModeId): void {
  playSelect()
  selectedMode.value = modeId
  applyModeDefaults(modeId)
}

function toggleTopic(topicId: string): void {
  playSelect()
  const idx = selectedTopicIds.value.indexOf(topicId)
  if (idx >= 0) {
    selectedTopicIds.value = selectedTopicIds.value.filter((id) => id !== topicId)
  } else {
    selectedTopicIds.value = [...selectedTopicIds.value, topicId]
  }
}

function selectNavSequential(): void {
  rulesForm.navigationMode = 'sequential_locked'
  rulesForm.allowAnswerChange = false
  playSelect()
}

function selectNavFreeSheet(): void {
  rulesForm.navigationMode = 'free_sheet'
  rulesForm.maxLives = 0
  rulesForm.questionTimeLimitSec = 0
  if (currentDescriptor.value?.id !== 'practice') {
    rulesForm.allowAnswerChange = true
    rulesForm.immediateFeedback = false
  }
  playSelect()
}

function handleAllowAnswerChange(): void {
  if (rulesForm.allowAnswerChange) {
    rulesForm.immediateFeedback = false
  }
}

function modeIcon(id: GameModeId): PixelIconName {
  if (id === 'practice') return 'book'
  if (id === 'time_attack') return 'bolt'
  if (id === 'survival') return 'heart'
  return 'controller'
}

function reviewFilterLabel(filter: ReviewFilter): string {
  const s = gameStore.progressSummary
  const count =
    filter === 'wrong'
      ? (s?.wrongCount ?? 0)
      : filter === 'flagged'
        ? (s?.flaggedCount ?? 0)
        : filter === 'wrong_or_flagged'
          ? (s?.wrongOrFlaggedCount ?? 0)
          : 0
  return t(`game.setup.reviewFilter.${filter}`, { count })
}

async function handleStartSession(): Promise<void> {
  if (!canPlaySolo.value) {
    return
  }
  playSelect()
  const caps = currentDescriptor.value?.capabilities
  const effectiveNav = caps?.supportsFreeSheet && (rulesForm.maxLives ?? 0) === 0
    ? (rulesForm.navigationMode ?? 'sequential_locked')
    : 'sequential_locked'
  const effectiveLives = caps?.supportsSurvival && effectiveNav !== 'free_sheet'
    ? Math.max(0, Number(rulesForm.maxLives) || 0)
    : 0
  const allowChange = effectiveNav === 'free_sheet' && Boolean(rulesForm.allowAnswerChange) && selectedMode.value !== 'practice'
  const immediate = selectedMode.value === 'practice'
    ? true
    : allowChange
      ? false
      : rulesForm.immediateFeedback

  const payloadRules: Partial<SessionRules> = {
    questionLimit: Number(rulesForm.questionLimit) || 0,
    navigationMode: effectiveNav,
    allowAnswerChange: allowChange,
    revealTiming: immediate ? 'immediate' : 'on_game_end',
    maxLives: effectiveLives,
    shuffleQuestions: rulesForm.shuffleQuestions,
    shuffleOptions: rulesForm.shuffleOptions,
    speedBonusEnabled: rulesForm.speedBonusEnabled,
    streakBonusEnabled: rulesForm.streakBonusEnabled,
    difficultyMultiplier: rulesForm.difficultyMultiplier,
    negativePenalty: Number(rulesForm.negativePenalty) || 0,
    immediateFeedback: immediate,
  }
  if (caps?.supportsTopicFilter && selectedTopicIds.value.length > 0) {
    payloadRules.topicIds = [...selectedTopicIds.value]
  }
  if (caps?.supportsReviewFilter) {
    payloadRules.reviewFilter = isRegisteredUser.value ? rulesForm.reviewFilter : 'all'
  }
  if (caps?.usesPerQuestionTimer && effectiveNav !== 'free_sheet') {
    payloadRules.questionTimeLimitSec = Number(rulesForm.questionTimeLimitSec) || 0
  }
  if (caps?.usesGlobalTimer) {
    payloadRules.globalTimeLimitSec = Number(rulesForm.globalTimeLimitSec) || 180
  }

  try {
    const res = await gameStore.startSession({
      quizId: quizId.value,
      mode: selectedMode.value,
      displayName: displayName.value.trim() || undefined,
      rules: payloadRules,
    })
    playSuccess()
    await router.push(`/sessions/${res.session.id}`)
  } catch {
    playError()
  }
}

watch(
  () => route.query.mode,
  (qMode) => {
    if (typeof qMode === 'string' && qMode) {
      selectedMode.value = qMode
      applyModeDefaults(qMode)
    }
  },
)

onMounted(async () => {
  gameStore.clearError()
  const qMode = typeof route.query.mode === 'string' ? route.query.mode : ''
  const tasks: Promise<unknown>[] = [quizStore.fetchQuizPublic(quizId.value), gameStore.fetchModes()]
  if (isRegisteredUser.value) {
    tasks.push(gameStore.fetchQuizProgress(quizId.value).catch(() => null))
  }
  await Promise.all(tasks)

  if (qMode && gameStore.modes.some((m) => m.id === qMode)) {
    selectedMode.value = qMode
  } else if (gameStore.modes.length > 0) {
    selectedMode.value = gameStore.modes[0].id
  }
  applyModeDefaults(selectedMode.value)
})
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-10 text-xs" @click="playNav">
        <ArrowLeft class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('game.setup.backHome') }}</span>
      </RouterLink>
      <span class="cb-badge cb-badge-amber">
        <PixelIcon name="controller" size="sm" />
        <span>{{ t('game.setup.badge') }}</span>
      </span>
    </div>

    <div v-if="gameStore.errorMessage || quizStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage || quizStore.errorMessage }}
    </div>

    <CyberSkeleton v-if="quizStore.loading && !quizStore.currentPublicQuiz" :rows="3" />

    <section v-else-if="quizStore.currentPublicQuiz" class="cb-dialog p-5 sm:p-6">
      <div class="space-y-2.5">
        <div class="flex flex-wrap items-center gap-2">
          <span class="cb-badge cb-badge-cyan">{{ quizStore.currentPublicQuiz.categoryName }}</span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            <PixelIcon name="scroll" size="sm" />
            <span>{{ t('home.questionsCountLabel', { count: quizStore.currentPublicQuiz.questionCount }) }}</span>
          </span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            {{ t('home.topicsCountLabel', { count: quizStore.currentPublicQuiz.topicCount }) }}
          </span>
        </div>
        <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
          {{ quizStore.currentPublicQuiz.title }}
        </h1>
        <p v-if="quizStore.currentPublicQuiz.description" class="max-w-3xl text-sm leading-relaxed text-[var(--cb-px-muted)]">
          {{ quizStore.currentPublicQuiz.description }}
        </p>
      </div>
    </section>

    <section v-if="!canPlaySolo" role="status" class="cb-alert-warn flex flex-wrap items-center justify-between gap-3 p-4 text-sm font-semibold">
      <div class="flex items-center gap-2">
        <Lock class="h-4 w-4 shrink-0" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ soloDisabledNotice }}</span>
      </div>
      <RouterLink v-if="!authStore.isAuthenticated" :to="ROUTE_PATHS.LOGIN" class="cb-btn cb-btn-cyan min-h-10 px-3.5 text-xs" @click="playNav">
        {{ t('nav.login') }}
      </RouterLink>
    </section>

    <section class="space-y-3">
      <h2 class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
        {{ t('game.setup.selectModeTitle') }}
      </h2>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <button
          v-for="mode in gameStore.modes"
          :key="mode.id"
          type="button"
          :data-test="`mode-card-${mode.id}`"
          :aria-pressed="selectedMode === mode.id"
          class="cb-panel flex min-h-40 flex-col justify-between p-4 text-left transition-colors"
          :class="
            selectedMode === mode.id
              ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-active)] shadow-[0_0_0_1px_var(--cb-px-cyan),3px_3px_0_var(--cb-px-border-lo)]'
              : 'hover:border-[var(--cb-px-steel-hi)] hover:bg-[var(--cb-px-bg-hover)]'
          "
          @click="selectMode(mode.id)"
        >
          <div class="space-y-3">
            <div class="flex items-center justify-between gap-2">
              <PixelIcon :name="modeIcon(mode.id)" size="lg" />
              <span v-if="mode.capabilities.usesPerQuestionTimer" class="cb-badge cb-badge-cyan">
                {{ t('game.mode.badge.perQuestionTimer') }}
              </span>
              <span v-else-if="mode.capabilities.usesGlobalTimer" class="cb-badge cb-badge-amber">
                {{ t('game.mode.badge.globalTimer') }}
              </span>
              <span v-else class="cb-badge cb-badge-emerald">
                {{ t('game.mode.badge.untimed') }}
              </span>
            </div>

            <div>
              <h3 class="text-base font-extrabold text-[var(--cb-px-text)]">{{ t(mode.nameKey) }}</h3>
              <p class="mt-1 text-xs leading-relaxed text-[var(--cb-px-muted)]">{{ t(mode.descriptionKey) }}</p>
            </div>
          </div>

          <div class="mt-4 flex flex-wrap gap-1.5 border-t border-[var(--cb-px-border-steel)] pt-3">
            <span v-if="mode.capabilities.supportsImmediateReview" class="cb-badge cb-badge-neutral text-[10px]">
              {{ t('game.mode.badge.immediateReview') }}
            </span>
            <span v-if="mode.capabilities.supportsPause" class="cb-badge cb-badge-neutral text-[10px]">
              {{ t('game.mode.badge.pauseable') }}
            </span>
          </div>
        </button>
      </div>
    </section>

    <section v-if="currentDescriptor" class="cb-panel space-y-5 p-5 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-[var(--cb-px-border-steel)] pb-3">
        <div class="flex items-center gap-2">
          <Sliders class="h-4 w-4 text-[var(--cb-px-cyan)]" :stroke-width="2.25" aria-hidden="true" />
          <h2 class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-text)]">
            {{ t('game.setup.customizeTitle') }}
          </h2>
        </div>
        <button
          v-if="hasQuizDefaultRules"
          type="button"
          data-test="apply-quiz-defaults-btn"
          class="cb-btn cb-btn-secondary min-h-10 px-3 text-xs"
          @click="applyQuizDefaultPreset"
        >
          {{ t('game.setup.applyQuizDefaultsBtn') }}
        </button>
      </div>

      <div v-if="appliedDefaultsNotice" role="status" class="cb-alert-success px-3 py-2 text-xs font-semibold">
        {{ t('game.setup.quizDefaultsApplied') }}
      </div>

      <div class="grid gap-5 md:grid-cols-2">
        <div v-if="!isRegisteredUser" class="md:col-span-2">
          <label for="solo-player-name" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.playerNameLabel') }}
          </label>
          <input
            id="solo-player-name"
            v-model="displayName"
            type="text"
            maxlength="40"
            class="cb-input max-w-md"
            :placeholder="t('game.setup.playerNamePlaceholder')"
          />
        </div>

        <div v-if="currentDescriptor.capabilities.usesGlobalTimer">
          <label for="global-duration" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.globalDurationLabel') }}
          </label>
          <div class="flex flex-wrap items-center gap-2">
            <button
              v-for="sec in [60, 120, 180, 300]"
              :key="sec"
              type="button"
              class="cb-btn cb-hud min-h-10 px-3 text-xs"
              :class="rulesForm.globalTimeLimitSec === sec ? 'cb-btn-cyan' : 'cb-btn-secondary'"
              @click="rulesForm.globalTimeLimitSec = sec; playSelect()"
            >
              {{ sec }}s
            </button>
            <input
              id="global-duration"
              v-model.number="rulesForm.globalTimeLimitSec"
              type="number"
              min="30"
              max="1800"
              class="cb-input w-24"
            />
          </div>
        </div>

        <div v-if="currentDescriptor.capabilities.usesPerQuestionTimer && rulesForm.navigationMode !== 'free_sheet'">
          <label for="question-duration" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.questionDurationLabel') }}
          </label>
          <input
            id="question-duration"
            v-model.number="rulesForm.questionTimeLimitSec"
            type="number"
            min="0"
            max="600"
            class="cb-input"
          />
        </div>

        <div v-if="currentDescriptor.capabilities.supportsSurvival && rulesForm.navigationMode !== 'free_sheet'">
          <label for="max-lives" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.maxLivesLabel') }}
          </label>
          <div class="flex flex-wrap items-center gap-2">
            <button
              v-for="lv in (currentDescriptor.id === 'survival' ? [1, 3, 5] : [0, 1, 3, 5])"
              :key="lv"
              type="button"
              :data-test="`lives-preset-${lv}`"
              class="cb-btn cb-hud min-h-10 px-3 text-xs"
              :class="rulesForm.maxLives === lv ? 'cb-btn-cyan' : 'cb-btn-secondary'"
              @click="rulesForm.maxLives = lv; playSelect()"
            >
              {{ lv === 0 ? '∞' : `♥ ${lv}` }}
            </button>
            <input
              id="max-lives"
              v-model.number="rulesForm.maxLives"
              type="number"
              :min="currentDescriptor.id === 'survival' ? 1 : 0"
              max="10"
              class="cb-input w-20"
            />
          </div>
        </div>

        <div v-if="currentDescriptor.capabilities.supportsFreeSheet && (rulesForm.maxLives ?? 0) === 0">
          <span class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.navigationModeLabel') }}
          </span>
          <div class="flex flex-wrap gap-2">
            <button
              type="button"
              data-test="nav-sequential-btn"
              class="cb-btn min-h-10 px-3 text-xs"
              :class="rulesForm.navigationMode !== 'free_sheet' ? 'cb-btn-cyan' : 'cb-btn-secondary'"
              @click="selectNavSequential"
            >
              {{ t('game.setup.navSequential') }}
            </button>
            <button
              type="button"
              data-test="nav-freesheet-btn"
              class="cb-btn min-h-10 px-3 text-xs"
              :class="rulesForm.navigationMode === 'free_sheet' ? 'cb-btn-cyan' : 'cb-btn-secondary'"
              @click="selectNavFreeSheet"
            >
              {{ t('game.setup.navFreeSheet') }}
            </button>
          </div>
        </div>

        <div>
          <label for="question-limit" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.questionLimitLabel') }}
          </label>
          <input
            id="question-limit"
            v-model.number="rulesForm.questionLimit"
            type="number"
            min="0"
            max="200"
            class="cb-input"
          />
        </div>

        <div v-if="currentDescriptor.capabilities.supportsScoring">
          <label for="negative-penalty" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('game.setup.negativePenaltyLabel') }}
          </label>
          <input
            id="negative-penalty"
            v-model.number="rulesForm.negativePenalty"
            type="number"
            min="0"
            max="500"
            class="cb-input"
          />
        </div>
      </div>

      <div
        v-if="currentDescriptor.capabilities.supportsTopicFilter && (quizStore.currentPublicQuiz?.topics.length ?? 0) > 0"
        class="space-y-2 border-t-2 border-[var(--cb-px-border-steel)] pt-4"
      >
        <p class="text-xs font-bold text-[var(--cb-px-text)]">{{ t('game.setup.topicsFilterTitle') }}</p>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="topic in quizStore.currentPublicQuiz?.topics ?? []"
            :key="topic.id"
            type="button"
            class="cb-btn min-h-10 px-3 text-xs"
            :class="selectedTopicIds.includes(topic.id) ? 'cb-btn-cyan' : 'cb-btn-secondary'"
            @click="toggleTopic(topic.id)"
          >
            {{ topic.title }}
          </button>
        </div>
      </div>

      <div
        v-if="currentDescriptor.capabilities.supportsReviewFilter"
        class="space-y-2 border-t-2 border-[var(--cb-px-border-steel)] pt-4"
      >
        <p class="text-xs font-bold text-[var(--cb-px-text)]">{{ t('game.setup.reviewFilterTitle') }}</p>
        <div class="grid gap-2.5 sm:grid-cols-2">
          <label
            v-for="rf in (['all', 'wrong', 'flagged', 'wrong_or_flagged'] as ReviewFilter[])"
            :key="rf"
            class="cb-panel-muted flex min-h-11 items-center gap-2.5 px-3 py-2 text-xs font-semibold text-[var(--cb-px-text)]"
            :class="{ 'opacity-55': rf !== 'all' && !isRegisteredUser }"
          >
            <input
              v-model="rulesForm.reviewFilter"
              :data-test="`review-filter-${rf}`"
              type="radio"
              name="reviewFilter"
              :value="rf"
              :disabled="rf !== 'all' && !isRegisteredUser"
              class="h-4 w-4 accent-[var(--cb-px-cyan)]"
            />
            <span>{{ reviewFilterLabel(rf) }}</span>
          </label>
        </div>
        <p v-if="!isRegisteredUser" class="text-xs font-medium text-[var(--cb-px-amber)]">
          {{ t('game.setup.reviewRequiresLogin') }}
        </p>
      </div>

      <div class="grid gap-2.5 border-t-2 border-[var(--cb-px-border-steel)] pt-4 sm:grid-cols-2">
        <label class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
          <input v-model="rulesForm.shuffleQuestions" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
          <span>{{ t('game.setup.shuffleQuestions') }}</span>
        </label>
        <label class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
          <input v-model="rulesForm.shuffleOptions" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
          <span>{{ t('game.setup.shuffleOptions') }}</span>
        </label>
        <template v-if="currentDescriptor.capabilities.supportsScoring">
          <label class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
            <input v-model="rulesForm.speedBonusEnabled" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
            <span>{{ t('game.setup.speedBonus') }}</span>
          </label>
          <label class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
            <input v-model="rulesForm.streakBonusEnabled" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
            <span>{{ t('game.setup.streakBonus') }}</span>
          </label>
          <label class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
            <input v-model="rulesForm.difficultyMultiplier" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
            <span>{{ t('game.setup.difficultyMultiplier') }}</span>
          </label>
        </template>
        <label
          v-if="rulesForm.navigationMode === 'free_sheet' && currentDescriptor.id !== 'practice'"
          class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]"
        >
          <input
            v-model="rulesForm.allowAnswerChange"
            data-test="allow-answer-change-checkbox"
            type="checkbox"
            class="h-4 w-4 accent-[var(--cb-px-cyan)]"
            @change="handleAllowAnswerChange"
          />
          <span>{{ t('game.setup.allowAnswerChange') }}</span>
        </label>
        <label
          v-if="currentDescriptor.capabilities.supportsImmediateReview && currentDescriptor.id === 'classic' && !rulesForm.allowAnswerChange"
          class="flex min-h-9 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]"
        >
          <input v-model="rulesForm.immediateFeedback" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
          <span>{{ t('game.setup.immediateFeedback') }}</span>
        </label>
      </div>

      <div class="flex justify-end border-t-2 border-[var(--cb-px-border-steel)] pt-4">
        <button
          type="button"
          data-test="start-session-btn"
          :disabled="!canPlaySolo || gameStore.mutating || !quizStore.currentPublicQuiz"
          class="cb-btn cb-btn-primary min-h-11 px-7"
          @click="handleStartSession"
        >
          <Play class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
          <span>{{ gameStore.mutating ? t('game.setup.startingBtn') : t('game.setup.startBtn') }}</span>
        </button>
      </div>
    </section>
  </div>
</template>
