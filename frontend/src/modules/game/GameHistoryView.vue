<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowRight, Play, Radio, Trophy } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberEmptyState from '@/shared/components/CyberEmptyState.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath } from '@/shared/constants/routes'
import { useGameStore } from '@/shared/stores/gameStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'

const gameStore = useGameStore()
const roomStore = useRoomStore()
const { playSelect, playNav } = useRetroSfx()

const activeTab = ref<'solo' | 'rooms'>('solo')
const selectedMode = ref('')
const currentPage = ref(0)
const roomPage = ref(0)
const PAGE_SIZE = 20

async function loadSoloHistory(modeFilter = selectedMode.value, page = 0): Promise<void> {
  selectedMode.value = modeFilter
  currentPage.value = Math.max(0, page)
  await gameStore.fetchHistory({
    mode: modeFilter || undefined,
    limit: PAGE_SIZE,
    offset: currentPage.value * PAGE_SIZE,
  })
}

async function loadRoomHistory(page = 0): Promise<void> {
  roomPage.value = Math.max(0, page)
  await roomStore.fetchRoomHistory({
    limit: PAGE_SIZE,
    offset: roomPage.value * PAGE_SIZE,
  })
}

function switchHistoryTab(tab: 'solo' | 'rooms'): void {
  playSelect()
  activeTab.value = tab
  if (tab === 'rooms' && roomStore.roomHistory.length === 0) {
    void loadRoomHistory(0)
  }
}

function handleFilter(modeFilter: string): void {
  playSelect()
  void loadSoloHistory(modeFilter, 0)
}

function handlePage(delta: number): void {
  const next = currentPage.value + delta
  if (next < 0) return
  playSelect()
  void loadSoloHistory(selectedMode.value, next)
}

function handleRoomPage(delta: number): void {
  const next = roomPage.value + delta
  if (next < 0) return
  playSelect()
  void loadRoomHistory(next)
}

onMounted(async () => {
  await loadSoloHistory('', 0)
})
</script>

<template>
  <div class="space-y-6">
    <section class="cb-dialog flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:justify-between">
      <div class="space-y-1">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="scroll" size="md" />
          <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-2xl">
            {{ t('game.history.title') }}
          </h1>
        </div>
        <p class="text-xs leading-relaxed text-[var(--cb-px-muted)]">{{ t('game.history.subtitle') }}</p>
      </div>

      <div role="tablist" class="flex flex-wrap gap-2">
        <button
          type="button"
          role="tab"
          data-testid="history-tab-solo"
          :aria-selected="activeTab === 'solo'"
          class="cb-tab"
          :class="activeTab === 'solo' ? 'cb-tab-active' : ''"
          @click="switchHistoryTab('solo')"
        >
          {{ t('history.tabSolo') }}
        </button>
        <button
          type="button"
          role="tab"
          data-testid="history-tab-rooms"
          :aria-selected="activeTab === 'rooms'"
          class="cb-tab"
          :class="activeTab === 'rooms' ? 'cb-tab-active' : ''"
          @click="switchHistoryTab('rooms')"
        >
          <Radio class="mr-1.5 inline h-3.5 w-3.5" aria-hidden="true" />
          {{ t('history.tabRooms') }}
        </button>
      </div>
    </section>

    <template v-if="activeTab === 'solo'">
      <div class="flex flex-wrap gap-2">
        <button
          v-for="opt in [
            { id: '', label: t('game.history.filterAll') },
            { id: 'classic', label: t('game.mode.classic.name') },
            { id: 'practice', label: t('game.mode.practice.name') },
            { id: 'time_attack', label: t('game.mode.time_attack.name') },
            { id: 'survival', label: t('game.mode.survival.name') },
          ]"
          :key="opt.id"
          type="button"
          class="cb-btn text-xs"
          :class="selectedMode === opt.id ? 'cb-btn-cyan' : 'cb-btn-secondary'"
          @click="handleFilter(opt.id)"
        >
          {{ opt.label }}
        </button>
      </div>

      <div v-if="gameStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
        {{ gameStore.errorMessage }}
      </div>

      <CyberEmptyState
        v-if="!gameStore.loading && gameStore.historyItems.length === 0"
        :title="t('game.history.empty')"
        icon="scroll"
      />

      <div v-else class="space-y-3">
        <article
          v-for="item in gameStore.historyItems"
          :key="item.sessionId"
          class="cb-card flex flex-wrap items-center justify-between gap-4 p-4"
        >
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-2">
              <span class="cb-badge cb-badge-cyan">{{ t(`game.mode.${item.mode}.name`) }}</span>
              <span
                class="cb-badge"
                :class="
                  item.status === 'completed'
                    ? 'cb-badge-emerald'
                    : item.status === 'paused'
                      ? 'cb-badge-amber'
                      : 'cb-badge-neutral'
                "
              >
                {{ t(`game.history.status.${item.status}`) }}
              </span>
              <span v-if="item.rank" class="cb-badge cb-badge-amber">
                {{ t('game.result.rankLabel', { rank: item.rank }) }} · {{ item.accuracyPercent }}%
              </span>
            </div>
            <h2 class="text-base font-bold text-[var(--cb-px-text)]">{{ item.quizTitle }}</h2>
            <p class="cb-hud text-xs text-[var(--cb-px-muted)]">
              {{
                t('game.history.metaSummary', {
                  correct: item.correctCount,
                  answered: item.answeredCount,
                  total: item.totalQuestions,
                  score: item.score,
                })
              }}
            </p>
          </div>

          <RouterLink
            v-if="item.status === 'completed'"
            :to="`/sessions/${item.sessionId}/result`"
            class="cb-btn cb-btn-primary text-xs"
            @click="playNav"
          >
            <span>{{ t('game.history.viewResultBtn') }}</span>
            <ArrowRight class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          </RouterLink>
          <RouterLink
            v-else
            :to="`/sessions/${item.sessionId}`"
            class="cb-btn cb-btn-amber text-xs"
            @click="playNav"
          >
            <Play class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.history.resumeBtn') }}</span>
          </RouterLink>
        </article>

        <div
          v-if="gameStore.historyTotal > PAGE_SIZE || currentPage > 0"
          class="cb-panel-muted flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs font-semibold text-[var(--cb-px-text)]"
        >
          <span class="cb-hud">
            {{
              t('game.history.pageSummary', {
                from: currentPage * PAGE_SIZE + 1,
                to: Math.min(gameStore.historyTotal, currentPage * PAGE_SIZE + gameStore.historyItems.length),
                total: gameStore.historyTotal,
              })
            }}
          </span>
          <div class="flex gap-2">
            <button
              type="button"
              data-test="history-prev-btn"
              :disabled="currentPage === 0 || gameStore.loading"
              class="cb-btn cb-btn-secondary min-h-9 px-3 text-xs"
              @click="handlePage(-1)"
            >
              {{ t('game.history.prevPage') }}
            </button>
            <button
              type="button"
              data-test="history-next-btn"
              :disabled="(currentPage + 1) * PAGE_SIZE >= gameStore.historyTotal || gameStore.loading"
              class="cb-btn cb-btn-secondary min-h-9 px-3 text-xs"
              @click="handlePage(1)"
            >
              {{ t('game.history.nextPage') }}
            </button>
          </div>
        </div>
      </div>
    </template>

    <template v-else>
      <div v-if="roomStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
        {{ roomStore.errorMessage }}
      </div>

      <CyberEmptyState
        v-if="!roomStore.loading && roomStore.roomHistory.length === 0"
        :title="t('history.roomEmptyTitle')"
        :subtitle="t('history.roomEmptySubtitle')"
        icon="trophy"
      />

      <div v-else class="space-y-3">
        <article
          v-for="item in roomStore.roomHistory"
          :key="item.sessionId"
          class="cb-card flex flex-wrap items-center justify-between gap-4 p-4"
        >
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-2">
              <span class="cb-badge cb-badge-amber cb-hud">
                {{ t('history.roomCodeCol', { code: item.roomCode }) }}
              </span>
              <span class="cb-badge cb-badge-cyan">{{ t(`room.mode.${item.mode}`) }}</span>
              <span class="cb-badge cb-badge-emerald cb-hud">
                <Trophy class="h-3 w-3" aria-hidden="true" />
                {{ t('history.rankCol', { rank: item.rankPosition, total: item.totalPlayers }) }}
              </span>
            </div>
            <h2 class="text-base font-bold text-[var(--cb-px-text)]">{{ item.quizTitle }}</h2>
            <p class="cb-hud text-xs text-[var(--cb-px-muted)]">
              {{
                t('game.history.metaSummary', {
                  correct: item.correctCount,
                  answered: item.answeredCount,
                  total: item.totalQuestions,
                  score: item.score,
                })
              }}
            </p>
          </div>

          <RouterLink :to="buildRoomPath(item.roomCode)" class="cb-btn cb-btn-secondary text-xs" @click="playNav">
            <span>{{ t('game.history.viewResultBtn') }}</span>
            <ArrowRight class="h-4 w-4" aria-hidden="true" />
          </RouterLink>
        </article>

        <div
          v-if="roomStore.roomHistoryTotal > PAGE_SIZE || roomPage > 0"
          class="cb-panel-muted flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs font-semibold text-[var(--cb-px-text)]"
        >
          <span class="cb-hud">
            {{
              t('game.history.pageSummary', {
                from: roomPage * PAGE_SIZE + 1,
                to: Math.min(roomStore.roomHistoryTotal, roomPage * PAGE_SIZE + roomStore.roomHistory.length),
                total: roomStore.roomHistoryTotal,
              })
            }}
          </span>
          <div class="flex gap-2">
            <button
              type="button"
              :disabled="roomPage === 0 || roomStore.loading"
              class="cb-btn cb-btn-secondary min-h-9 px-3 text-xs"
              @click="handleRoomPage(-1)"
            >
              {{ t('game.history.prevPage') }}
            </button>
            <button
              type="button"
              :disabled="(roomPage + 1) * PAGE_SIZE >= roomStore.roomHistoryTotal || roomStore.loading"
              class="cb-btn cb-btn-secondary min-h-9 px-3 text-xs"
              @click="handleRoomPage(1)"
            >
              {{ t('game.history.nextPage') }}
            </button>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
