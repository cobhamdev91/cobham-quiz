<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Alert, Badge, Button, Card, EmptyState, PixelIcon } from '@cobham/ui-vue'
import { ArrowRight, Play, Radio, Trophy } from 'lucide-vue-next'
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
          <PixelIcon name="scroll" :size="24" />
          <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-2xl">
            {{ t('game.history.title') }}
          </h1>
        </div>
        <p class="text-xs leading-relaxed text-[var(--cb-muted)]">{{ t('game.history.subtitle') }}</p>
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
        <Button
          v-for="opt in [
            { id: '', label: t('game.history.filterAll') },
            { id: 'classic', label: t('game.mode.classic.name') },
            { id: 'practice', label: t('game.mode.practice.name') },
            { id: 'time_attack', label: t('game.mode.time_attack.name') },
            { id: 'survival', label: t('game.mode.survival.name') },
          ]"
          :key="opt.id"
          :variant="selectedMode === opt.id ? 'info' : 'secondary'"
          size="xs"
          class="text-xs"
          @click="handleFilter(opt.id)"
        >
          {{ opt.label }}
        </Button>
      </div>

      <Alert v-if="gameStore.errorMessage" tone="danger" class="text-sm font-medium">
        {{ gameStore.errorMessage }}
      </Alert>

      <EmptyState
        v-if="!gameStore.loading && gameStore.historyItems.length === 0"
        :title="t('game.history.empty')"
        description=""
        icon="scroll"
      />

      <div v-else class="space-y-3">
        <Card
          v-for="item in gameStore.historyItems"
          :key="item.sessionId"
          flush
        >
          <div class="flex flex-wrap items-center justify-between gap-4 p-4">
            <div class="space-y-1.5">
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="info">{{ t(`game.mode.${item.mode}.name`) }}</Badge>
                <Badge :variant="item.status === 'completed' ? 'primary' : item.status === 'paused' ? 'warn' : 'neutral'">
                  {{ t(`game.history.status.${item.status}`) }}
                </Badge>
                <Badge v-if="item.rank" variant="warn">
                  {{ t('game.result.rankLabel', { rank: item.rank }) }} · {{ item.accuracyPercent }}%
                </Badge>
              </div>
              <h2 class="text-base font-bold text-[var(--cb-text)]">{{ item.quizTitle }}</h2>
              <p class="cb-mono text-xs text-[var(--cb-muted)]">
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
              class="cb-btn cb-btn-warn text-xs"
              @click="playNav"
            >
              <Play class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('game.history.resumeBtn') }}</span>
            </RouterLink>
          </div>
        </Card>

        <div
          v-if="gameStore.historyTotal > PAGE_SIZE || currentPage > 0"
          class="cb-panel-recessed flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs font-semibold text-[var(--cb-text)]"
        >
          <span class="cb-mono">
            {{
              t('game.history.pageSummary', {
                from: currentPage * PAGE_SIZE + 1,
                to: Math.min(gameStore.historyTotal, currentPage * PAGE_SIZE + gameStore.historyItems.length),
                total: gameStore.historyTotal,
              })
            }}
          </span>
          <div class="flex gap-2">
            <Button
              data-test="history-prev-btn"
              variant="secondary"
              size="xs"
              :disabled="currentPage === 0 || gameStore.loading"
              class="min-h-9 px-3 text-xs"
              @click="handlePage(-1)"
            >
              {{ t('game.history.prevPage') }}
            </Button>
            <Button
              data-test="history-next-btn"
              variant="secondary"
              size="xs"
              :disabled="(currentPage + 1) * PAGE_SIZE >= gameStore.historyTotal || gameStore.loading"
              class="min-h-9 px-3 text-xs"
              @click="handlePage(1)"
            >
              {{ t('game.history.nextPage') }}
            </Button>
          </div>
        </div>
      </div>
    </template>

    <template v-else>
      <Alert v-if="roomStore.errorMessage" tone="danger" class="text-sm font-medium">
        {{ roomStore.errorMessage }}
      </Alert>

      <EmptyState
        v-if="!roomStore.loading && roomStore.roomHistory.length === 0"
        :title="t('history.roomEmptyTitle')"
        :description="t('history.roomEmptySubtitle')"
        icon="trophy"
      />

      <div v-else class="space-y-3">
        <Card
          v-for="item in roomStore.roomHistory"
          :key="item.sessionId"
          flush
        >
          <div class="flex flex-wrap items-center justify-between gap-4 p-4">
            <div class="space-y-1.5">
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="warn" class="cb-mono">
                  {{ t('history.roomCodeCol', { code: item.roomCode }) }}
                </Badge>
                <Badge variant="info">{{ t(`room.mode.${item.mode}`) }}</Badge>
                <Badge variant="primary" class="cb-mono">
                  <Trophy class="h-3 w-3" aria-hidden="true" />
                  {{ t('history.rankCol', { rank: item.rankPosition, total: item.totalPlayers }) }}
                </Badge>
              </div>
              <h2 class="text-base font-bold text-[var(--cb-text)]">{{ item.quizTitle }}</h2>
              <p class="cb-mono text-xs text-[var(--cb-muted)]">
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
          </div>
        </Card>

        <div
          v-if="roomStore.roomHistoryTotal > PAGE_SIZE || roomPage > 0"
          class="cb-panel-recessed flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs font-semibold text-[var(--cb-text)]"
        >
          <span class="cb-mono">
            {{
              t('game.history.pageSummary', {
                from: roomPage * PAGE_SIZE + 1,
                to: Math.min(roomStore.roomHistoryTotal, roomPage * PAGE_SIZE + roomStore.roomHistory.length),
                total: roomStore.roomHistoryTotal,
              })
            }}
          </span>
          <div class="flex gap-2">
            <Button
              variant="secondary"
              size="xs"
              :disabled="roomPage === 0 || roomStore.loading"
              class="min-h-9 px-3 text-xs"
              @click="handleRoomPage(-1)"
            >
              {{ t('game.history.prevPage') }}
            </Button>
            <Button
              variant="secondary"
              size="xs"
              :disabled="(roomPage + 1) * PAGE_SIZE >= roomStore.roomHistoryTotal || roomStore.loading"
              class="min-h-9 px-3 text-xs"
              @click="handleRoomPage(1)"
            >
              {{ t('game.history.nextPage') }}
            </Button>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
