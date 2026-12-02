import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import GameHistoryView from '@/modules/game/GameHistoryView.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'

describe('GameHistoryView dual Solo and Multiplayer tabs', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('switches between Solo history tab and Multiplayer room history tab cleanly', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'jwt'
    authStore.user = { id: 'u-1', role: 'player', isGuest: false, capabilities: {} }

    const gameStore = useGameStore()
    vi.spyOn(gameStore, 'fetchHistory').mockImplementation(async () => {
      const data = {
        items: [
          {
            sessionId: 'sess-1',
            quizTitle: 'Bài Solo 1',
            mode: 'classic',
            status: 'completed' as const,
            score: 300,
            accuracyPercent: 90,
            correctCount: 9,
            answeredCount: 10,
            totalQuestions: 10,
            rank: 'A',
            createdAt: '2026-12-01T10:00:00Z',
          },
        ],
        total: 1,
      }
      gameStore.historyItems = data.items
      gameStore.historyTotal = data.total
      return data
    })

    const roomStore = useRoomStore()
    const roomHistorySpy = vi.spyOn(roomStore, 'fetchRoomHistory').mockImplementation(async () => {
      const data = {
        items: [
          {
            roomId: 'r-1',
            roomCode: 'AB12CD',
            sessionId: 'rs-1',
            quizTitle: 'Đấu trường Tốc độ',
            mode: 'speed_race' as const,
            status: 'completed',
            score: 480,
            rankPosition: 1,
            totalPlayers: 6,
            correctCount: 8,
            answeredCount: 8,
            totalQuestions: 10,
            createdAt: '2026-12-01T11:00:00Z',
          },
        ],
        total: 1,
        limit: 20,
        offset: 0,
      }
      roomStore.roomHistory = data.items
      roomStore.roomHistoryTotal = data.total
      return data
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/history', name: 'game-history', component: GameHistoryView },
        { path: '/sessions/:id/result', name: 'game-result', component: { template: '<div>Res</div>' } },
        { path: '/rooms/:code', name: 'room', component: { template: '<div>Room</div>' } },
      ],
    })
    await router.push('/history')
    await router.isReady()

    const wrapper = mount(GameHistoryView, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.text()).toContain('Bài Solo 1')

    await wrapper.get('[data-testid="history-tab-rooms"]').trigger('click')
    await flushPromises()

    expect(roomHistorySpy).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Đấu trường Tốc độ')
    expect(wrapper.text()).toContain(t('history.roomCodeCol', { code: 'AB12CD' }))
    expect(wrapper.text()).toContain(t('history.rankCol', { rank: 1, total: 6 }))
  })
})
