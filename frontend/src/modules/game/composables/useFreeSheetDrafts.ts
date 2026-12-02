import { onBeforeUnmount, reactive, ref, watch, type ComputedRef, type Ref } from 'vue'
import { useGameStore } from '@/shared/stores/gameStore'
import { isSubmissionComplete } from '@/shared/utils/questionSubmission'
import { t } from '@/shared/i18n/vi'
import type { GameQuestionDTO, GameSessionSnapshot, QuestionSubmission } from '@/shared/types/index'

interface UseFreeSheetDraftsOptions {
  session: ComputedRef<GameSessionSnapshot | null>
  isFreeSheet: ComputedRef<boolean>
  activeQuestionDTO: ComputedRef<GameQuestionDTO | null>
  isCurrentSheetLocked: ComputedRef<boolean>
  isPaused: ComputedRef<boolean>
  settledAnswerIds: ComputedRef<Set<string>>
  submission: Ref<QuestionSubmission | undefined>
  onQuestionSwitch?: () => void
}

/**
 * Encapsulates Free-Sheet question navigation, debounced draft persistence, and draft hydration.
 */
export function useFreeSheetDrafts(options: UseFreeSheetDraftsOptions) {
  const gameStore = useGameStore()

  const activeSheetIndex = ref(0)
  const localDrafts = reactive<Record<string, QuestionSubmission>>({})
  const hydratingSheet = ref(false)
  const draftStatusLabel = ref('')
  let draftSaveTimer: ReturnType<typeof setTimeout> | null = null

  function clearDraftSaveTimer(): void {
    if (draftSaveTimer !== null) {
      clearTimeout(draftSaveTimer)
      draftSaveTimer = null
    }
  }

  function resetDraftState(): void {
    clearDraftSaveTimer()
    activeSheetIndex.value = 0
    for (const key of Object.keys(localDrafts)) {
      delete localDrafts[key]
    }
    draftStatusLabel.value = ''
  }

  function mergeServerDrafts(drafts: Record<string, QuestionSubmission> | undefined): void {
    if (!drafts) {
      return
    }
    for (const [qId, payload] of Object.entries(drafts)) {
      if (!localDrafts[qId]) {
        localDrafts[qId] = payload
      }
    }
  }

  function hydrateCurrentSheetQuestion(): void {
    if (!options.isFreeSheet.value || !options.activeQuestionDTO.value) {
      return
    }
    const qId = options.activeQuestionDTO.value.id
    hydratingSheet.value = true
    options.submission.value = localDrafts[qId] ?? options.session.value?.drafts?.[qId] ?? undefined
    hydratingSheet.value = false
  }

  async function flushDraftSave(questionId?: string, sub?: QuestionSubmission): Promise<void> {
    clearDraftSaveTimer()
    const s = options.session.value
    const q = questionId
      ? s?.questions?.find((item) => item.id === questionId)
      : options.activeQuestionDTO.value
    const payload = sub ?? options.submission.value
    if (!s || !q || !options.isFreeSheet.value || s.status !== 'in_progress') {
      return
    }
    if (options.settledAnswerIds.value.has(q.id) || !isSubmissionComplete(q.type, payload)) {
      return
    }
    try {
      draftStatusLabel.value = t('game.hud.draftSaving')
      await gameStore.putDraft(s.id, q.id, payload!)
      draftStatusLabel.value = t('game.hud.draftSaved')
    } catch {
      draftStatusLabel.value = ''
    }
  }

  async function selectSheetQuestion(targetIdx: number): Promise<void> {
    const qs = options.session.value?.questions ?? []
    if (targetIdx < 0 || targetIdx >= qs.length || targetIdx === activeSheetIndex.value) {
      return
    }
    options.onQuestionSwitch?.()
    const prevQ = options.activeQuestionDTO.value
    const prevSub = options.submission.value
    if (prevQ && !options.isCurrentSheetLocked.value && isSubmissionComplete(prevQ.type, prevSub)) {
      localDrafts[prevQ.id] = prevSub!
      await flushDraftSave(prevQ.id, prevSub)
    } else {
      clearDraftSaveTimer()
    }
    activeSheetIndex.value = targetIdx
    hydrateCurrentSheetQuestion()
  }

  watch(
    options.submission,
    (newSub) => {
      if (
        hydratingSheet.value ||
        !options.isFreeSheet.value ||
        options.isCurrentSheetLocked.value ||
        options.isPaused.value
      ) {
        return
      }
      const q = options.activeQuestionDTO.value
      if (!q) {
        return
      }
      if (isSubmissionComplete(q.type, newSub)) {
        localDrafts[q.id] = newSub!
        clearDraftSaveTimer()
        draftSaveTimer = setTimeout(() => {
          void flushDraftSave(q.id, newSub)
        }, 300)
      }
    },
    { deep: true },
  )

  onBeforeUnmount(() => {
    clearDraftSaveTimer()
  })

  return {
    activeSheetIndex,
    localDrafts,
    draftStatusLabel,
    clearDraftSaveTimer,
    resetDraftState,
    mergeServerDrafts,
    hydrateCurrentSheetQuestion,
    flushDraftSave,
    selectSheetQuestion,
  }
}
