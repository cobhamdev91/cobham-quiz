<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Crown, Eye, Flag, Heart, Radio, Send, SkipForward, Trophy } from 'lucide-vue-next'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import GameTimerBar from '@/shared/components/game/GameTimerBar.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useRoomStore } from '@/shared/stores/roomStore'
import { isSubmissionComplete } from '@/shared/utils/questionSubmission'
import { t, translateTeamName, translateTeamSignal } from '@/shared/i18n/vi'
import type { AnswerSchema, PublicQuestionItem, QuestionContent, QuestionSubmission } from '@/shared/types/index'

const TEAM_SIGNALS = [
  { wire: 'signal_sure', key: 'room.arena.signals.signal_sure' },
  { wire: 'signal_unsure', key: 'room.arena.signals.signal_unsure' },
  { wire: 'signal_wait', key: 'room.arena.signals.signal_wait' },
  { wire: 'signal_agree', key: 'room.arena.signals.signal_agree' },
] as const

const roomStore = useRoomStore()
const { playSelect, playSuccess, playError } = useRetroSfx()

const submission = ref<QuestionSubmission | undefined>(undefined)
const submitting = ref(false)

const snap = computed(() => roomStore.activeRoom!)
const room = computed(() => snap.value.room)
const sess = computed(() => snap.value.session)
const currentQ = computed(() => snap.value.currentQuestion)
const questionProp = computed<PublicQuestionItem | null>(() => {
  const q = currentQ.value
  if (!q) return null
  return {
    id: q.id,
    quizId: room.value.quizId ?? '',
    topicId: q.topicId,
    type: q.type,
    content: q.content,
    settings: q.settings,
    orderIndex: q.orderIndex,
  }
})
const currentMember = computed(() => snap.value.currentMember)
const isHost = computed(() => roomStore.isHost)
const isSpectatingHost = computed(() => isHost.value && !room.value.hostParticipates)
const isTeamCoop = computed(() => room.value.mode === 'team_coop')
const isConsensusCoop = computed(
  () => isTeamCoop.value && room.value.config.teamConfig.teamAnswerPolicy === 'consensus_coop',
)
const isLiveQuiz = computed(() => room.value.mode === 'live_quiz')
const roundPhase = computed(() => sess.value?.roundPhase ?? 'question_active')

const myLeaderboardRow = computed(() =>
  snap.value.leaderboard?.find((e) => e.memberId === currentMember.value?.id) ?? null,
)
const myTeam = computed(() =>
  currentMember.value?.teamId
    ? snap.value.teams.find((tm) => tm.id === currentMember.value?.teamId) ?? null
    : null,
)
const isCaptain = computed(
  () => Boolean(myTeam.value && currentMember.value && myTeam.value.captainMemberId === currentMember.value.id),
)
const isEliminated = computed(
  () => myLeaderboardRow.value?.status === 'eliminated' || (isConsensusCoop.value && myTeam.value?.status === 'eliminated'),
)
const livesRemaining = computed(() => {
  if (room.value.config.rules.maxLives <= 0) return 0
  if (isConsensusCoop.value && myTeam.value) return myTeam.value.remainingLives
  return myLeaderboardRow.value?.remainingLives ?? room.value.config.rules.maxLives
})

const alignedServerNow = computed(() => {
  void sess.value?.version
  void sess.value?.questionStartedAt
  void currentQ.value?.id
  return new Date(Date.now() + roomStore.clockOffsetMs).toISOString()
})
const maxLives = computed(() => room.value.config.rules.maxLives)

const questionDisabled = computed(() => {
  if (roundPhase.value !== 'question_active') return true
  if (isSpectatingHost.value || isEliminated.value) return true
  if (snap.value.mySubmitted) return true
  return false
})

const hasRevealSchema = computed(
  () =>
    Boolean(
      snap.value.lastReveal?.answerSchema &&
        typeof snap.value.lastReveal.answerSchema === 'object' &&
        Object.keys(snap.value.lastReveal.answerSchema).length > 0,
    ),
)

const hasValidSubmission = computed(() =>
  isSubmissionComplete(currentQ.value?.type, submission.value),
)

watch(
  () => currentQ.value?.id,
  () => {
    submission.value = undefined
  },
)

function handleSelectionChange(val: QuestionSubmission): void {
  submission.value = val
  if (isConsensusCoop.value && currentQ.value && !questionDisabled.value) {
    playSelect()
    void roomStore.submitTeamDraft(room.value.id, currentQ.value.id, val).catch(() => undefined)
  }
}

async function handleSubmitIndividual(): Promise<void> {
  if (!currentQ.value || !hasValidSubmission.value || submitting.value) return
  submitting.value = true
  try {
    await roomStore.submitAnswer(room.value.id, currentQ.value.id, submission.value)
    playSuccess()
  } catch {
    playError()
  } finally {
    submitting.value = false
  }
}

async function handleHostReveal(): Promise<void> {
  await roomStore.revealQuestion(room.value.id).catch(() => {
    playError()
  })
}

async function handleHostNext(): Promise<void> {
  await roomStore.nextQuestion(room.value.id).catch(() => {
    playError()
  })
}

async function handleHostFinish(): Promise<void> {
  await roomStore.finishMatch(room.value.id).catch(() => {
    playError()
  })
}

async function handleCaptainLock(): Promise<void> {
  if (!currentQ.value || submitting.value) return
  submitting.value = true
  try {
    await roomStore.lockTeamAnswer(
      room.value.id,
      currentQ.value.id,
      hasValidSubmission.value ? submission.value : undefined,
    )
    playSuccess()
  } catch {
    playError()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="roomStore.errorMessage" role="alert" class="cb-alert-error p-3 text-sm font-medium">
      {{ roomStore.errorMessage }}
    </div>

    <div class="cb-panel space-y-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <span class="cb-badge cb-badge-cyan">
            {{ t(`room.mode.${room.mode}`) }}
          </span>
          <span v-if="sess" class="cb-badge cb-badge-amber cb-hud">
            {{ sess.currentQuestionIndex + 1 }} / {{ sess.totalQuestions }}
          </span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            {{ t('room.arena.submittedCount', { count: snap.submittedCount, total: snap.activePlayerCount }) }}
          </span>
          <span
            class="cb-badge"
            :class="roomStore.wsStatus === 'connected' ? 'cb-badge-emerald' : 'cb-badge-amber'"
          >
            <Radio class="h-3 w-3" aria-hidden="true" />
            <span>{{ roomStore.wsStatus === 'connected' ? t('room.arena.wsLive') : t('room.arena.wsConnecting') }}</span>
          </span>
        </div>

        <div v-if="maxLives > 0 && !isSpectatingHost" class="flex items-center gap-1">
          <Heart
            v-for="idx in maxLives"
            :key="idx"
            class="h-5 w-5"
            :class="idx <= livesRemaining ? 'fill-[var(--cb-px-crimson-border)] text-[var(--cb-px-crimson)]' : 'fill-transparent text-[var(--cb-px-dim)]'"
            :stroke-width="2.25"
            aria-hidden="true"
          />
        </div>
      </div>

      <GameTimerBar
        v-if="sess?.questionDeadlineAt && roundPhase === 'question_active'"
        :label="t('game.hud.questionTimerLabel')"
        :started-at="sess.questionStartedAt"
        :deadline-at="sess.questionDeadlineAt"
        :server-now="alignedServerNow"
        :total-duration-sec="room.config.rules.questionTimeLimitSec"
        :grace-ms="400"
      />
      <p
        v-else-if="isLiveQuiz && roundPhase === 'question_active'"
        class="cb-panel-muted cb-hud px-3 py-1.5 text-xs font-bold text-[var(--cb-px-emerald)]"
      >
        {{ t('room.arena.untimedLabel') }}
      </p>

      <div
        v-if="room.mode === 'one_vs_one' && roundPhase === 'question_active' && !isSpectatingHost"
        class="px-3 py-1.5 text-xs font-bold"
        :class="roomStore.opponentSubmitted ? 'cb-alert-success' : 'cb-panel-muted text-[var(--cb-px-muted)]'"
      >
        {{ roomStore.opponentSubmitted ? t('room.arena.opponentSubmitted') : t('room.arena.opponentThinking') }}
      </div>

      <div v-if="isEliminated" class="cb-alert-warn flex items-center gap-2 p-3 text-sm font-bold">
        <Eye class="h-4 w-4 shrink-0" aria-hidden="true" />
        <span>{{ t('room.arena.spectatorEliminated') }}</span>
      </div>
    </div>

    <div v-if="isHost" class="cb-dialog space-y-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-amber)]">
          {{ isLiveQuiz || !room.hostParticipates ? t('room.arena.hostPresenterMode') : t('room.lobby.roleHost') }}
        </span>
        <div class="flex flex-wrap gap-2">
          <button
            v-if="roundPhase === 'question_active' && (isLiveQuiz || !room.hostParticipates)"
            type="button"
            class="cb-btn cb-btn-amber min-h-11"
            @click="handleHostReveal"
          >
            <Eye class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.arena.revealBtn') }}</span>
          </button>
          <button
            v-if="roundPhase === 'question_ended' && (isLiveQuiz || !room.hostParticipates)"
            type="button"
            class="cb-btn cb-btn-cyan min-h-11"
            @click="handleHostNext"
          >
            <SkipForward class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.arena.nextBtn') }}</span>
          </button>
          <button type="button" class="cb-btn cb-btn-secondary min-h-11" @click="handleHostFinish">
            <Flag class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.arena.finishEarlyBtn') }}</span>
          </button>
        </div>
      </div>
    </div>

    <div class="grid gap-5 lg:grid-cols-3">
      <div class="space-y-4 lg:col-span-2">
        <div v-if="questionProp && roundPhase === 'question_active'" class="cb-panel space-y-4 p-4 sm:p-5">
          <QuestionRenderer
            :question="questionProp"
            :model-value="submission"
            :disabled="questionDisabled"
            @update:model-value="handleSelectionChange"
          />

          <div
            v-if="isConsensusCoop && !isSpectatingHost && myTeam"
            class="cb-panel-muted space-y-3 p-3.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-extrabold text-[var(--cb-px-text)]">
                {{ t('room.arena.teamDraftsTitle') }} — {{ translateTeamName(myTeam.name) }}
              </span>
              <span v-if="isCaptain" class="cb-badge cb-badge-amber">
                <Crown class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('room.lobby.captainBadge') }}</span>
              </span>
            </div>

            <div class="flex flex-wrap gap-1.5">
              <span
                v-for="d in snap.teamDrafts ?? []"
                :key="d.memberId"
                class="max-w-full break-all border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-2.5 py-1 text-xs font-semibold text-[var(--cb-px-text)]"
              >
                {{ d.displayName }}: {{ d.canonicalKey }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1.5">
              <span class="text-xs font-bold text-[var(--cb-px-muted)]">{{ t('room.arena.signalLabel') }}</span>
              <button
                v-for="sig in TEAM_SIGNALS"
                :key="sig.wire"
                type="button"
                class="cb-btn cb-btn-secondary min-h-9 px-2.5 py-1 text-xs"
                @click="playSelect(); roomStore.sendTeamSignal(sig.wire)"
              >
                {{ t(sig.key) }}
              </button>
            </div>

            <div v-if="roomStore.recentSignals.length > 0" class="max-h-28 space-y-1 overflow-y-auto pr-1">
              <p
                v-for="(s, idx) in roomStore.recentSignals"
                :key="idx"
                class="text-xs font-semibold text-[var(--cb-px-cyan)]"
              >
                {{ s.displayName }}: "{{ translateTeamSignal(s.signal) }}"
              </p>
            </div>

            <p v-if="snap.mySubmitted" class="cb-alert-success p-3 text-sm font-bold">
              {{ t('room.arena.youSubmitted') }}
            </p>
            <button
              v-else-if="isCaptain && !isEliminated"
              type="button"
              :disabled="submitting"
              class="cb-btn cb-btn-amber min-h-11 w-full"
              @click="handleCaptainLock"
            >
              {{ t('room.arena.lockTeamBtn') }}
            </button>
          </div>

          <div v-else-if="!isSpectatingHost && !isEliminated">
            <p v-if="snap.mySubmitted" class="cb-alert-success p-3 text-sm font-bold">
              {{ t('room.arena.youSubmitted') }}
            </p>
            <button
              v-else
              type="button"
              :disabled="!hasValidSubmission || submitting"
              class="cb-btn cb-btn-primary min-h-11 w-full text-base"
              @click="handleSubmitIndividual"
            >
              <Send class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('game.hud.submitBtn') }}</span>
            </button>
          </div>
        </div>

        <div v-if="roundPhase === 'question_ended' && snap.lastReveal" class="cb-dialog space-y-4 p-5">
          <ScoreDeltaBanner
            v-if="snap.lastReveal.yourResult"
            :points-awarded="snap.lastReveal.yourResult.pointsDelta"
            :breakdown="snap.lastReveal.yourResult.scoreBreakdown"
          />

          <AnswerRevealBox
            v-if="currentQ && hasRevealSchema"
            :type="currentQ.type"
            :content="currentQ.content as unknown as QuestionContent"
            :answer-schema="snap.lastReveal.answerSchema as AnswerSchema"
          />
          <p v-else class="cb-panel-muted px-3 py-2 text-xs font-semibold text-[var(--cb-px-muted)]">
            {{ t('room.arena.revealAtGameEnd') }}
          </p>

          <p
            v-if="snap.lastReveal.explanation"
            class="border-l-2 border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-muted)] px-3 py-2 text-xs leading-relaxed text-[var(--cb-px-text)]"
          >
            {{ snap.lastReveal.explanation }}
          </p>

          <div
            v-if="snap.lastReveal.optionCounts && snap.lastReveal.optionCounts.length > 0"
            class="cb-panel-muted p-3"
          >
            <p class="mb-2 text-xs font-bold text-[var(--cb-px-text)]">{{ t('room.arena.histogramTitle') }}</p>
            <div class="space-y-1.5">
              <div
                v-for="opt in snap.lastReveal.optionCounts"
                :key="opt.key"
                class="cb-hud flex items-center justify-between border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-2.5 py-1 text-xs"
              >
                <span class="font-bold text-[var(--cb-px-text)]">{{ opt.key }}</span>
                <span class="text-[var(--cb-px-cyan)]">{{ opt.count }}</span>
              </div>
            </div>
          </div>

          <p class="text-center text-sm font-bold text-[var(--cb-px-cyan)]">
            {{ isLiveQuiz ? t('room.arena.waitHostNext') : t('room.arena.autoNextNotice') }}
          </p>
        </div>
      </div>

      <aside class="space-y-4 lg:sticky lg:top-0">
        <div v-if="snap.teamLeaderboard && snap.teamLeaderboard.length > 0" class="cb-panel p-4">
          <h2 class="mb-3 flex items-center gap-2 text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-amber)]">
            <Trophy class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.arena.teamLeaderboardTitle') }}</span>
          </h2>
          <div class="max-h-56 space-y-2 overflow-y-auto pr-1">
            <div
              v-for="tm in snap.teamLeaderboard"
              :key="tm.teamId"
              class="cb-panel-muted flex items-center justify-between gap-2 px-3 py-2 text-sm"
              :style="{ borderLeftWidth: '5px', borderLeftColor: tm.color || 'var(--cb-px-cyan)' }"
            >
              <span class="min-w-0 truncate font-bold text-[var(--cb-px-text)]">
                #{{ tm.rank }} {{ translateTeamName(tm.name) }}
              </span>
              <span class="cb-hud shrink-0 text-sm font-extrabold text-[var(--cb-px-amber)]">
                {{ t('room.arena.pointsDelta', { delta: tm.score }) }}
              </span>
            </div>
          </div>
        </div>

        <div class="cb-panel p-4">
          <h2 class="mb-3 flex items-center gap-2 text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
            <Trophy class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.arena.leaderboardTitle') }}</span>
          </h2>
          <ul
            data-testid="arena-leaderboard-list"
            class="max-h-96 space-y-2 overflow-y-auto pr-1 lg:max-h-[calc(100vh-19rem)]"
          >
            <li
              v-for="entry in snap.leaderboard ?? []"
              :key="entry.memberId"
              class="flex items-center justify-between gap-2 border-2 px-3 py-2 text-sm"
              :class="
                entry.memberId === currentMember?.id
                  ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-active)]'
                  : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-muted)]'
              "
            >
              <span class="flex min-w-0 flex-wrap items-center gap-1.5 font-bold text-[var(--cb-px-text)]">
                <span class="truncate">#{{ entry.rank }} {{ entry.displayName }}</span>
                <span v-if="entry.status === 'eliminated'" class="cb-badge cb-badge-crimson text-[10px]">
                  {{ t('room.arena.eliminatedShort') }}
                </span>
              </span>
              <span class="cb-hud shrink-0 text-base font-extrabold text-[var(--cb-px-amber)]">
                {{ entry.score }}
              </span>
            </li>
          </ul>
        </div>
      </aside>
    </div>
  </div>
</template>
