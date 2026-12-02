<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Crown, Eye, Flag, Heart, Radio, Send, SkipForward, Trophy } from 'lucide-vue-next'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import GameTimerBar from '@/shared/components/game/GameTimerBar.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'
import type { AnswerSchema, PublicQuestionItem, QuestionContent, QuestionSubmission } from '@/shared/types/api'

const TEAM_SIGNALS = [
  { wire: 'Chắc chắn', key: 'room.arena.signals.sure' },
  { wire: 'Phân vân', key: 'room.arena.signals.unsure' },
  { wire: 'Chờ chút', key: 'room.arena.signals.wait' },
  { wire: 'Đồng ý', key: 'room.arena.signals.agree' },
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

const hasValidSubmission = computed(() => {
  if (!submission.value || typeof submission.value !== 'object') return false
  const rec = submission.value as Record<string, unknown>
  if ('selectedOptionId' in rec) return Boolean(rec.selectedOptionId)
  if ('selectedOptionIds' in rec) return Array.isArray(rec.selectedOptionIds) && rec.selectedOptionIds.length > 0
  if ('value' in rec) return typeof rec.value === 'boolean'
  if ('text' in rec) return String(rec.text ?? '').trim().length > 0
  if ('blanks' in rec) return Boolean(rec.blanks && Object.keys(rec.blanks as object).length > 0)
  if ('pairs' in rec) return Boolean(rec.pairs && Object.keys(rec.pairs as object).length > 0)
  return false
})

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
  <div class="space-y-5">
    <div v-if="roomStore.errorMessage" role="alert" class="gba-alert-error p-3 text-sm font-medium">
      {{ roomStore.errorMessage }}
    </div>

    <!-- Arena HUD Bar -->
    <div class="gba-panel space-y-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <span class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
            {{ t(`room.mode.${room.mode}`) }}
          </span>
          <span
            v-if="sess"
            class="border-2 border-[#1E293B] bg-[#FEF9E7] px-2.5 py-0.5 font-pixel text-base font-bold text-[#1E293B]"
          >
            {{ sess.currentQuestionIndex + 1 }} / {{ sess.totalQuestions }}
          </span>
          <span class="gba-badge gba-badge-neutral">
            {{ t('room.arena.submittedCount', { count: snap.submittedCount, total: snap.activePlayerCount }) }}
          </span>
          <span
            class="inline-flex items-center gap-1 border border-[#1E293B] px-2 py-0.5 text-xs font-semibold"
            :class="roomStore.wsStatus === 'connected' ? 'bg-[#DCFCE7] text-[#14532D]' : 'bg-[#FEF3C7] text-[#78350F]'"
          >
            <Radio class="h-3 w-3" />
            <span>{{ roomStore.wsStatus === 'connected' ? t('room.arena.wsLive') : t('room.arena.wsConnecting') }}</span>
          </span>
        </div>

        <!-- Survival Hearts HUD (Player or Consensus Team) -->
        <div v-if="maxLives > 0 && !isSpectatingHost" class="flex items-center gap-1">
          <Heart
            v-for="idx in maxLives"
            :key="idx"
            class="h-5 w-5"
            :class="idx <= livesRemaining ? 'fill-[#DC2626] text-[#1E293B]' : 'fill-transparent text-[#94A3B8]'"
            :stroke-width="2.25"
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
        class="border-2 border-[#1E293B] bg-[#FEF9E7] px-3 py-1.5 text-xs font-bold text-[#1E293B]"
      >
        {{ t('room.arena.untimedLabel') }}
      </p>

      <!-- 1v1 Live Opponent Status -->
      <div
        v-if="room.mode === 'one_vs_one' && roundPhase === 'question_active' && !isSpectatingHost"
        class="border-2 border-[#1E293B] px-3 py-1.5 text-xs font-bold"
        :class="roomStore.opponentSubmitted ? 'bg-[#DCFCE7] text-[#14532D]' : 'bg-[#FFFDF5] text-[#475569]'"
      >
        {{ roomStore.opponentSubmitted ? t('room.arena.opponentSubmitted') : t('room.arena.opponentThinking') }}
      </div>

      <!-- Survival Eliminated Banner -->
      <div v-if="isEliminated" class="gba-alert-warn flex items-center gap-2 p-3 text-sm font-bold">
        <Eye class="h-4 w-4 shrink-0" />
        <span>{{ t('room.arena.spectatorEliminated') }}</span>
      </div>
    </div>

    <!-- Live Quiz / Host Presenter & Match Controls -->
    <div v-if="isHost" class="gba-dialog space-y-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="font-pixel text-xl font-bold text-[#1E293B]">
          {{ isLiveQuiz || !room.hostParticipates ? t('room.arena.hostPresenterMode') : t('room.lobby.roleHost') }}
        </span>
        <div class="flex flex-wrap gap-2">
          <button
            v-if="roundPhase === 'question_active' && (isLiveQuiz || !room.hostParticipates)"
            type="button"
            class="gba-btn gba-btn-gold"
            @click="roomStore.revealQuestion(room.id)"
          >
            <Eye class="h-4 w-4" />
            <span>{{ t('room.arena.revealBtn') }}</span>
          </button>
          <button
            v-if="roundPhase === 'question_ended' && (isLiveQuiz || !room.hostParticipates)"
            type="button"
            class="gba-btn gba-btn-primary"
            @click="roomStore.nextQuestion(room.id)"
          >
            <SkipForward class="h-4 w-4" />
            <span>{{ t('room.arena.nextBtn') }}</span>
          </button>
          <button type="button" class="gba-btn gba-btn-secondary" @click="roomStore.finishMatch(room.id)">
            <Flag class="h-4 w-4" />
            <span>{{ t('room.arena.finishEarlyBtn') }}</span>
          </button>
        </div>
      </div>
    </div>

    <div class="grid gap-5 lg:grid-cols-3">
      <!-- Question Stage + Reveal -->
      <div class="space-y-4 lg:col-span-2">
        <div v-if="questionProp && roundPhase === 'question_active'" class="gba-panel space-y-4 p-5">
          <QuestionRenderer
            :question="questionProp"
            :model-value="submission"
            :disabled="questionDisabled"
            @update:model-value="handleSelectionChange"
          />

          <!-- Consensus Co-op Teammate Drafts & Quick Signals -->
          <div
            v-if="isConsensusCoop && !isSpectatingHost && myTeam"
            class="space-y-3 border-[2.5px] border-[#1E293B] bg-[#FEF9E7] p-3.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-pixel text-lg font-bold text-[#1E293B]">
                {{ t('room.arena.teamDraftsTitle') }} — {{ myTeam.name }}
              </span>
              <span v-if="isCaptain" class="gba-badge gba-badge-gold">
                <Crown class="h-3.5 w-3.5" />
                <span>{{ t('room.lobby.captainBadge') }}</span>
              </span>
            </div>

            <div class="flex flex-wrap gap-1.5">
              <span
                v-for="d in snap.teamDrafts ?? []"
                :key="d.memberId"
                class="max-w-full break-all border border-[#1E293B] bg-[#FFFDF5] px-2.5 py-1 text-xs font-semibold text-[#1E293B]"
              >
                {{ d.displayName }}: {{ d.canonicalKey }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1.5">
              <span class="text-xs font-bold text-[#475569]">{{ t('room.arena.signalLabel') }}</span>
              <button
                v-for="sig in TEAM_SIGNALS"
                :key="sig.wire"
                type="button"
                class="border-2 border-[#1E293B] bg-[#FFFDF5] px-2.5 py-1 text-xs font-bold text-[#1E293B] hover:bg-[#DBEAFE]"
                @click="playSelect(); roomStore.sendTeamSignal(sig.wire)"
              >
                {{ t(sig.key) }}
              </button>
            </div>

            <div v-if="roomStore.recentSignals.length > 0" class="space-y-1">
              <p
                v-for="(s, idx) in roomStore.recentSignals"
                :key="idx"
                class="text-xs font-semibold text-[#2563EB]"
              >
                {{ s.displayName }}: "{{ s.signal }}"
              </p>
            </div>

            <p v-if="snap.mySubmitted" class="gba-alert-success p-3 text-sm font-bold">
              {{ t('room.arena.youSubmitted') }}
            </p>
            <button
              v-else-if="isCaptain && !isEliminated"
              type="button"
              :disabled="submitting"
              class="gba-btn gba-btn-gold w-full"
              @click="handleCaptainLock"
            >
              {{ t('room.arena.lockTeamBtn') }}
            </button>
          </div>

          <!-- Standard Individual Submit Button -->
          <div v-else-if="!isSpectatingHost && !isEliminated">
            <p v-if="snap.mySubmitted" class="gba-alert-success p-3 text-sm font-bold">
              {{ t('room.arena.youSubmitted') }}
            </p>
            <button
              v-else
              type="button"
              :disabled="!hasValidSubmission || submitting"
              class="gba-btn gba-btn-gold w-full text-lg"
              @click="handleSubmitIndividual"
            >
              <Send class="h-4 w-4" />
              <span>{{ t('game.hud.submitBtn') }}</span>
            </button>
          </div>
        </div>

        <!-- Question Reveal State -->
        <div v-if="roundPhase === 'question_ended' && snap.lastReveal" class="gba-dialog space-y-4 p-5">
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
            :explanation="snap.lastReveal.explanation"
          />
          <p v-else class="border-2 border-[#1E293B] bg-[#FEF9E7] px-3 py-2 text-xs font-semibold text-[#475569]">
            {{ t('room.arena.revealAtGameEnd') }}
          </p>

          <div
            v-if="snap.lastReveal.optionCounts && snap.lastReveal.optionCounts.length > 0"
            class="border-2 border-[#1E293B] bg-[#FFFDF5] p-3"
          >
            <p class="mb-2 text-xs font-bold text-[#1E293B]">{{ t('room.arena.histogramTitle') }}</p>
            <div class="space-y-1.5">
              <div
                v-for="opt in snap.lastReveal.optionCounts"
                :key="opt.key"
                class="flex items-center justify-between border border-[#E7DEC0] bg-[#FEF9E7] px-2.5 py-1 text-xs font-mono"
              >
                <span class="font-bold text-[#1E293B]">{{ opt.key }}</span>
                <span>{{ opt.count }}</span>
              </div>
            </div>
          </div>

          <p class="text-center text-sm font-bold text-[#2563EB]">
            {{ isLiveQuiz ? t('room.arena.waitHostNext') : t('room.arena.autoNextNotice') }}
          </p>
        </div>
      </div>

      <!-- Live Pixel Leaderboard & Team Standings -->
      <aside class="space-y-4">
        <div v-if="snap.teamLeaderboard && snap.teamLeaderboard.length > 0" class="gba-panel p-4">
          <h2 class="mb-3 flex items-center gap-2 font-pixel text-xl font-bold text-[#1E293B]">
            <Trophy class="h-4 w-4 text-[#D97706]" />
            <span>{{ t('room.arena.teamLeaderboardTitle') }}</span>
          </h2>
          <div class="space-y-2">
            <div
              v-for="tm in snap.teamLeaderboard"
              :key="tm.teamId"
              class="flex items-center justify-between gap-2 border-2 border-[#1E293B] bg-[#FFFDF5] px-3 py-2 text-sm"
              :style="{ borderLeftWidth: '6px', borderLeftColor: tm.color }"
            >
              <span class="min-w-0 truncate font-bold text-[#1E293B]">#{{ tm.rank }} {{ tm.name }}</span>
              <span class="shrink-0 font-pixel text-lg font-extrabold text-[#1E293B]">
                {{ t('room.arena.pointsDelta', { delta: tm.score }) }}
              </span>
            </div>
          </div>
        </div>

        <div class="gba-panel p-4">
          <h2 class="mb-3 flex items-center gap-2 font-pixel text-xl font-bold text-[#1E293B]">
            <Trophy class="h-4 w-4 text-[#2563EB]" />
            <span>{{ t('room.arena.leaderboardTitle') }}</span>
          </h2>
          <ul class="space-y-2">
            <li
              v-for="entry in snap.leaderboard ?? []"
              :key="entry.memberId"
              class="flex items-center justify-between gap-2 border-2 border-[#1E293B] px-3 py-2 text-sm"
              :class="entry.memberId === currentMember?.id ? 'bg-[#DBEAFE]' : 'bg-[#FFFDF5]'"
            >
              <span class="min-w-0 truncate font-bold text-[#1E293B]">
                #{{ entry.rank }} {{ entry.displayName }}
                <span v-if="entry.status === 'eliminated'" class="text-xs text-[#DC2626]">
                  {{ t('room.arena.eliminatedShort') }}
                </span>
              </span>
              <span class="shrink-0 font-pixel text-lg font-extrabold text-[#1E293B]">
                {{ entry.score }}
              </span>
            </li>
          </ul>
        </div>
      </aside>
    </div>
  </div>
</template>
