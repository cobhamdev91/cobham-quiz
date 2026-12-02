<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useRoomStore } from '@/shared/stores/roomStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type {
  ConsensusRule,
  QuizSummary,
  RoomModeId,
  TeamAggregation,
  TeamAnswerPolicy,
} from '@/shared/types/api'

const props = defineProps<{
  open: boolean
  quiz: QuizSummary | null
}>()

const emit = defineEmits<{
  close: []
  created: [code: string]
}>()

const roomStore = useRoomStore()
const systemStore = useSystemStore()
const { playSelect, playSuccess, playError } = useRetroSfx()

const mode = ref<RoomModeId>('speed_race')
const timeLimitSec = ref(20)
const maxLives = ref(0)
const maxPlayers = ref(20)
const passcode = ref('')
const hostParticipates = ref(true)
const allowLateJoin = ref(true)
const teamAnswerPolicy = ref<TeamAnswerPolicy>('consensus_coop')
const consensusRule = ref<ConsensusRule>('majority_vote')
const teamAggregation = ref<TeamAggregation>('sum')
const coopTargetScore = ref(0)
const coopTargetAccuracy = ref(0)
const creating = ref(false)
const localError = ref<string | null>(null)

const isStrictPublicMode = computed(() => systemStore.networkInfo?.networkMode === 'public')
const adminBlocksWan = computed(() => !systemStore.capabilities.allowWanRooms)
const serverMissingWan = computed(() => systemStore.networkInfo !== null && !systemStore.networkInfo.wanEnabled)
const hostOnWan = computed(() => systemStore.networkInfo?.clientIsPrivateLan === false)
const wanToggleDisabled = computed(
  () => adminBlocksWan.value || serverMissingWan.value || isStrictPublicMode.value || hostOnWan.value,
)
const cannotCreateDueToWanPolicy = computed(
  () => (isStrictPublicMode.value || hostOnWan.value) && (adminBlocksWan.value || serverMissingWan.value),
)
const wanDisabledReason = computed(() => {
  if (adminBlocksWan.value) return t('room.hostModal.allowWanAdminDisabled')
  if (serverMissingWan.value) return t('room.hostModal.allowWanServerUnconfigured')
  if (hostOnWan.value) return t('room.hostModal.allowWanLockedFromWan')
  return null
})

function computeDefaultAllowWan(): boolean {
  if (adminBlocksWan.value || serverMissingWan.value) {
    return false
  }
  return isStrictPublicMode.value || hostOnWan.value
}

const allowWan = ref<boolean>(computeDefaultAllowWan())

watch(
  () => [props.open, systemStore.networkInfo, systemStore.capabilities.allowWanRooms] as const,
  () => {
    allowWan.value = computeDefaultAllowWan()
  },
  { immediate: true },
)

const MODE_OPTIONS: RoomModeId[] = ['speed_race', 'one_vs_one', 'live_quiz', 'team_coop']

onMounted(() => {
  if (roomStore.modes.length === 0) {
    void roomStore.fetchModes().catch(() => undefined)
  }
})

watch(mode, (next) => {
  if (next === 'live_quiz') {
    hostParticipates.value = false
    allowLateJoin.value = true
    timeLimitSec.value = 20
  } else if (next === 'one_vs_one') {
    hostParticipates.value = true
    allowLateJoin.value = false
    maxPlayers.value = 2
    timeLimitSec.value = 20
  } else if (next === 'team_coop') {
    hostParticipates.value = true
    allowLateJoin.value = false
    timeLimitSec.value = 25
  } else {
    hostParticipates.value = true
    allowLateJoin.value = true
    timeLimitSec.value = 20
  }
})

const isOneVsOne = computed(() => mode.value === 'one_vs_one')
const isTeamCoop = computed(() => mode.value === 'team_coop')

async function handleCreate(): Promise<void> {
  if (!props.quiz || creating.value) return
  creating.value = true
  localError.value = null
  try {
    const res = await roomStore.createRoom({
      quizId: props.quiz.id,
      mode: mode.value,
      passcode: passcode.value.trim() || undefined,
      networkMode: allowWan.value ? 'public' : 'lan',
      hostParticipates: hostParticipates.value,
      allowLateJoin: isOneVsOne.value ? false : allowLateJoin.value,
      maxPlayers: isOneVsOne.value ? 2 : maxPlayers.value,
      config: {
        rules: {
          questionTimeLimitSec: timeLimitSec.value,
          shuffleQuestions: false,
          shuffleOptions: false,
          questionLimit: 0,
          speedBonusEnabled: timeLimitSec.value > 0,
          speedBonusMax: 50,
          streakBonusEnabled: true,
          streakStepBonus: 10,
          streakMaxCap: 5,
          difficultyMultiplier: true,
          negativePenalty: 0,
          minScore: 0,
          maxLives: maxLives.value,
          stopOnLastSurvivor: maxLives.value > 0 || isOneVsOne.value,
          earlyCloseOnAllSubmitted: mode.value !== 'live_quiz',
          navigationMode: 'sequential_locked',
          revealTiming: 'on_question_end',
        },
        teamConfig: {
          teamAnswerPolicy: teamAnswerPolicy.value,
          consensusRule: consensusRule.value,
          teamAggregation: teamAggregation.value,
          coopTargetScore: coopTargetScore.value > 0 ? coopTargetScore.value : undefined,
          coopTargetAccuracy: coopTargetAccuracy.value > 0 ? coopTargetAccuracy.value : undefined,
        },
      },
    })
    playSuccess()
    emit('created', res.room.room.code)
  } catch {
    playError()
    localError.value = roomStore.errorMessage
  } finally {
    creating.value = false
  }
}
</script>

<template>
  <div
    v-if="open && quiz"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
  >
    <div class="gba-dialog max-h-[90vh] w-full max-w-2xl overflow-y-auto p-6">
      <div class="mb-4 flex items-center justify-between gap-3 border-b-[3px] border-[#1E293B] pb-3">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="controller" size="md" />
          <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
            {{ t('room.hostModal.title') }}
          </h2>
        </div>
        <button
          type="button"
          class="gba-btn gba-btn-ghost gba-btn-compact p-2"
          :aria-label="t('room.hostModal.cancel')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" :stroke-width="2.25" />
        </button>
      </div>

      <p class="mb-4 border-2 border-[#1E293B] bg-[#FEF9E7] px-3 py-2 text-sm font-semibold text-[#1E293B]">
        {{ t('room.hostModal.quizLabel', { title: quiz.title }) }}
      </p>

      <div v-if="localError" role="alert" class="gba-alert-error mb-4 p-3 text-sm font-medium">
        {{ localError }}
      </div>

      <form class="space-y-4" @submit.prevent="handleCreate">
        <div>
          <label class="mb-2 block text-sm font-bold text-[#1E293B]">
            {{ t('room.hostModal.modeLabel') }}
          </label>
          <div class="grid gap-2 sm:grid-cols-2">
            <button
              v-for="m in MODE_OPTIONS"
              :key="m"
              type="button"
              class="min-h-11 border-[2.5px] border-[#1E293B] p-3 text-left transition-colors"
              :class="mode === m ? 'bg-[#DBEAFE] shadow-[2px_2px_0_#1E293B]' : 'bg-[#FFFDF5] hover:bg-[#FEF9E7]'"
              @click="playSelect(); mode = m"
            >
              <span class="block font-pixel text-lg font-extrabold text-[#1E293B]">
                {{ t(`room.mode.${m}`) }}
              </span>
              <span class="mt-0.5 block text-xs text-[#475569]">
                {{ t(`room.mode.${m}Desc`) }}
              </span>
            </button>
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-3">
          <div>
            <label for="host-time-limit" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.hostModal.timeLimitLabel') }}
            </label>
            <input
              id="host-time-limit"
              v-model.number="timeLimitSec"
              type="number"
              :min="mode === 'live_quiz' ? 0 : 5"
              max="300"
              class="gba-input"
            />
          </div>
          <div>
            <label for="host-max-lives" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.hostModal.maxLivesLabel') }}
            </label>
            <input
              id="host-max-lives"
              v-model.number="maxLives"
              type="number"
              min="0"
              max="10"
              class="gba-input"
            />
          </div>
          <div>
            <label for="host-max-players" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.hostModal.maxPlayersLabel') }}
            </label>
            <input
              id="host-max-players"
              v-model.number="maxPlayers"
              type="number"
              min="2"
              max="200"
              :disabled="isOneVsOne"
              class="gba-input"
            />
          </div>
        </div>

        <div>
          <label for="host-passcode" class="mb-1 block text-xs font-bold text-[#1E293B]">
            {{ t('room.hostModal.passcodeLabel') }}
          </label>
          <input
            id="host-passcode"
            v-model="passcode"
            type="text"
            maxlength="32"
            :placeholder="t('room.directory.passcodePlaceholder')"
            class="gba-input"
          />
        </div>

        <div class="space-y-2 border-2 border-[#1E293B] bg-[#FFFDF5] p-3">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-[#1E293B]">
            <input v-model="hostParticipates" type="checkbox" class="h-4 w-4 accent-[#2563EB]" />
            <span>{{ t('room.hostModal.hostParticipatesLabel') }}</span>
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-[#1E293B]">
            <input
              v-model="allowLateJoin"
              type="checkbox"
              :disabled="isOneVsOne"
              class="h-4 w-4 accent-[#2563EB]"
            />
            <span>{{ t('room.hostModal.allowLateJoinLabel') }}</span>
          </label>
          <div class="border-t border-[#E7DEC0] pt-2">
            <label
              class="flex items-center gap-2 text-sm font-semibold text-[#1E293B]"
              :class="wanToggleDisabled ? 'cursor-not-allowed opacity-70' : 'cursor-pointer'"
            >
              <input
                v-model="allowWan"
                name="allowWanRoom"
                type="checkbox"
                :disabled="wanToggleDisabled"
                class="h-4 w-4 accent-[#2563EB]"
              />
              <span>{{ t('room.hostModal.allowWanLabel') }}</span>
            </label>
            <p class="mt-1 pl-6 text-xs text-[#475569]">
              {{
                wanDisabledReason ??
                (allowWan ? t('room.hostModal.allowWanHintOn') : t('room.hostModal.allowWanHintOff'))
              }}
            </p>
          </div>
        </div>

        <div v-if="isTeamCoop" class="space-y-3 border-[2.5px] border-[#1E293B] bg-[#DBEAFE]/40 p-3.5">
          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label for="team-policy" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('room.hostModal.teamPolicyLabel') }}
              </label>
              <select id="team-policy" v-model="teamAnswerPolicy" class="gba-input">
                <option value="consensus_coop">{{ t('room.hostModal.teamPolicy.consensus_coop') }}</option>
                <option value="aggregate_battle">{{ t('room.hostModal.teamPolicy.aggregate_battle') }}</option>
              </select>
            </div>

            <div v-if="teamAnswerPolicy === 'consensus_coop'">
              <label for="consensus-rule" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('room.hostModal.consensusRuleLabel') }}
              </label>
              <select id="consensus-rule" v-model="consensusRule" class="gba-input">
                <option value="majority_vote">{{ t('room.hostModal.consensusRule.majority_vote') }}</option>
                <option value="captain_lock">{{ t('room.hostModal.consensusRule.captain_lock') }}</option>
              </select>
            </div>

            <div v-else>
              <label for="team-agg" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('room.hostModal.teamAggLabel') }}
              </label>
              <select id="team-agg" v-model="teamAggregation" class="gba-input">
                <option value="sum">{{ t('room.hostModal.teamAgg.sum') }}</option>
                <option value="avg">{{ t('room.hostModal.teamAgg.avg') }}</option>
              </select>
            </div>
          </div>

          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label for="coop-target" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('room.hostModal.targetScoreLabel') }}
              </label>
              <input
                id="coop-target"
                v-model.number="coopTargetScore"
                type="number"
                min="0"
                max="100000"
                class="gba-input"
              />
            </div>
            <div>
              <label for="coop-target-accuracy" class="mb-1 block text-xs font-bold text-[#1E293B]">
                {{ t('room.hostModal.targetAccuracyLabel') }}
              </label>
              <input
                id="coop-target-accuracy"
                v-model.number="coopTargetAccuracy"
                type="number"
                min="0"
                max="100"
                class="gba-input"
              />
            </div>
          </div>
        </div>

        <div class="flex flex-wrap justify-end gap-2 pt-2">
          <button type="button" class="gba-btn gba-btn-secondary" @click="emit('close')">
            {{ t('room.hostModal.cancel') }}
          </button>
          <button type="submit" :disabled="creating || cannotCreateDueToWanPolicy" class="gba-btn gba-btn-gold">
            {{ creating ? t('room.hostModal.creatingBtn') : t('room.hostModal.createBtn') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
