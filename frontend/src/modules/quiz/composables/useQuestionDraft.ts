import { reactive, watch, type Ref } from 'vue'
import { extractBlankTokens } from '@/shared/components/question/blankTokens'
import { t } from '@/shared/i18n/vi'
import type {
  AnswerSchema,
  ChoiceOption,
  ChoiceQuestionContent,
  EditorQuestionItem,
  FillBlankAnswerEntry,
  FillBlankContent,
  MatchingContent,
  MatchingItem,
  MediaRef,
  QuestionContent,
  QuestionInput,
  QuestionType,
  ShortAnswerContent,
} from '@/shared/types/index'

/**
 * Editable reactive state across all 6 MVP question types, preserving non-incompatible type fields when toggling type.
 */
export interface QuestionDraftState {
  questionId: string | null
  type: QuestionType
  topicId: string
  text: string
  media: MediaRef[]
  explanation: string
  difficulty: string
  basePoints: number
  timeLimit: number
  partialCredit: boolean
  options: ChoiceOption[]
  correctOptionId: string
  correctOptionIds: string[]
  correctValue: boolean
  placeholder: string
  shortAcceptedText: string
  caseSensitive: boolean
  trimWhitespace: boolean
  matchMode: 'exact' | 'contains'
  template: string
  blankIds: string[]
  blankAnswersText: Record<string, string>
  blankCaseSensitive: Record<string, boolean>
  blankTrimWhitespace: Record<string, boolean>
  leftItems: MatchingItem[]
  rightItems: MatchingItem[]
  pairs: Record<string, string>
}

function splitLines(raw: string, trimEach = true): string[] {
  const lines = raw.split('\n')
  return trimEach ? lines.map((line) => line.trim()).filter(Boolean) : lines.filter((line) => line.length > 0)
}

/**
 * Manages type-safe reactive drafting, non-destructive type switches, matching pair cleanup, and payload serialization.
 */
export function useQuestionDraft(selectedQuestion: () => EditorQuestionItem | null) {
  const draft = reactive<QuestionDraftState>({
    questionId: null,
    type: 'single_choice',
    topicId: '',
    text: '',
    media: [],
    explanation: '',
    difficulty: 'medium',
    basePoints: 100,
    timeLimit: 30,
    partialCredit: false,
    options: [
      { id: 'a', text: t('builder.defaultOptionA') },
      { id: 'b', text: t('builder.defaultOptionB') },
    ],
    correctOptionId: 'a',
    correctOptionIds: ['a'],
    correctValue: true,
    placeholder: '',
    shortAcceptedText: '',
    caseSensitive: false,
    trimWhitespace: true,
    matchMode: 'exact',
    template: t('builder.defaultFillTemplate'),
    blankIds: ['blank_1'],
    blankAnswersText: { blank_1: '' },
    blankCaseSensitive: { blank_1: false },
    blankTrimWhitespace: { blank_1: true },
    leftItems: [
      { id: 'l1', text: t('builder.defaultLeft1') },
      { id: 'l2', text: t('builder.defaultLeft2') },
    ],
    rightItems: [
      { id: 'r1', text: t('builder.defaultRight1') },
      { id: 'r2', text: t('builder.defaultRight2') },
    ],
    pairs: { l1: 'r1', l2: 'r2' },
  })

  function resetFromQuestion(q: EditorQuestionItem | null): void {
    if (!q) {
      draft.questionId = null
      draft.type = 'single_choice'
      draft.topicId = ''
      draft.text = ''
      draft.media = []
      draft.explanation = ''
      draft.difficulty = 'medium'
      draft.basePoints = 100
      draft.timeLimit = 30
      draft.partialCredit = false
      draft.options = [
        { id: 'a', text: t('builder.defaultOptionA') },
        { id: 'b', text: t('builder.defaultOptionB') },
      ]
      draft.correctOptionId = 'a'
      draft.correctOptionIds = ['a']
      draft.correctValue = true
      draft.placeholder = ''
      draft.shortAcceptedText = ''
      draft.caseSensitive = false
      draft.trimWhitespace = true
      draft.matchMode = 'exact'
      draft.template = t('builder.defaultFillTemplate')
      draft.blankIds = ['blank_1']
      draft.blankAnswersText = { blank_1: '' }
      draft.blankCaseSensitive = { blank_1: false }
      draft.blankTrimWhitespace = { blank_1: true }
      draft.leftItems = [
        { id: 'l1', text: t('builder.defaultLeft1') },
        { id: 'l2', text: t('builder.defaultLeft2') },
      ]
      draft.rightItems = [
        { id: 'r1', text: t('builder.defaultRight1') },
        { id: 'r2', text: t('builder.defaultRight2') },
      ]
      draft.pairs = { l1: 'r1', l2: 'r2' }
      return
    }

    draft.questionId = q.id
    draft.type = q.type
    draft.topicId = q.topicId ?? ''
    draft.explanation = q.explanation ?? ''
    draft.difficulty = q.settings.difficulty || 'medium'
    draft.basePoints = q.settings.basePoints || 100
    draft.timeLimit = q.settings.timeLimit || 30
    draft.partialCredit = Boolean(q.settings.partialCredit)
    draft.media = [...((q.content as { media?: MediaRef[] }).media ?? [])]

    if (q.type === 'single_choice' || q.type === 'multiple_choice') {
      const c = q.content as ChoiceQuestionContent
      draft.text = c.text ?? ''
      draft.options = (c.options ?? []).map((o) => ({ ...o }))
      if (q.type === 'single_choice') {
        draft.correctOptionId = (q.answerSchema as { correctOptionId?: string }).correctOptionId ?? draft.options[0]?.id ?? 'a'
      } else {
        draft.correctOptionIds = [...((q.answerSchema as { correctOptionIds?: string[] }).correctOptionIds ?? [])]
      }
    } else if (q.type === 'true_false') {
      draft.text = (q.content as { text?: string }).text ?? ''
      draft.correctValue = Boolean((q.answerSchema as { correctValue?: boolean }).correctValue)
    } else if (q.type === 'short_answer') {
      const c = q.content as ShortAnswerContent
      const a = q.answerSchema as {
        acceptedAnswers?: string[]
        caseSensitive?: boolean
        trimWhitespace?: boolean
        matchMode?: 'exact' | 'contains'
      }
      draft.text = c.text ?? ''
      draft.placeholder = c.placeholder ?? ''
      draft.shortAcceptedText = (a.acceptedAnswers ?? []).join('\n')
      draft.caseSensitive = Boolean(a.caseSensitive)
      draft.trimWhitespace = a.trimWhitespace ?? true
      draft.matchMode = a.matchMode ?? 'exact'
    } else if (q.type === 'fill_blank') {
      const c = q.content as FillBlankContent
      const a = (q.answerSchema as { blanks?: Record<string, FillBlankAnswerEntry> }).blanks ?? {}
      draft.template = c.template ?? ''
      draft.text = c.text ?? ''
      draft.blankIds = extractBlankTokens(draft.template)
      const ansText: Record<string, string> = {}
      const csMap: Record<string, boolean> = {}
      const trimMap: Record<string, boolean> = {}
      for (const bid of draft.blankIds) {
        ansText[bid] = (a[bid]?.acceptedAnswers ?? []).join('\n')
        csMap[bid] = Boolean(a[bid]?.caseSensitive)
        trimMap[bid] = a[bid]?.trimWhitespace ?? true
      }
      draft.blankAnswersText = ansText
      draft.blankCaseSensitive = csMap
      draft.blankTrimWhitespace = trimMap
    } else if (q.type === 'matching') {
      const c = q.content as MatchingContent
      const a = q.answerSchema as { pairs?: Record<string, string> }
      draft.text = c.text ?? ''
      draft.leftItems = (c.leftItems ?? []).map((i) => ({ ...i }))
      draft.rightItems = (c.rightItems ?? []).map((i) => ({ ...i }))
      draft.pairs = { ...(a.pairs ?? {}) }
    }
  }

  watch(selectedQuestion, resetFromQuestion, { immediate: true })

  watch(
    () => draft.template,
    (tmpl) => {
      if (draft.type !== 'fill_blank') return
      const ids = extractBlankTokens(tmpl)
      draft.blankIds = ids
      for (const id of ids) {
        if (!(id in draft.blankAnswersText)) draft.blankAnswersText[id] = ''
        if (!(id in draft.blankCaseSensitive)) draft.blankCaseSensitive[id] = false
        if (!(id in draft.blankTrimWhitespace)) draft.blankTrimWhitespace[id] = true
      }
    },
  )

  function addOption(): void {
    const nextChar = String.fromCharCode(97 + draft.options.length)
    const id = draft.options.some((o) => o.id === nextChar) ? `opt_${draft.options.length + 1}` : nextChar
    draft.options.push({ id, text: '' })
  }

  function removeOption(idx: number): void {
    if (draft.options.length <= 2) return
    const removed = draft.options.splice(idx, 1)[0]
    if (removed && draft.correctOptionId === removed.id) {
      draft.correctOptionId = draft.options[0]?.id ?? ''
    }
    if (removed) {
      draft.correctOptionIds = draft.correctOptionIds.filter((id) => id !== removed.id)
    }
  }

  function toggleCorrectMulti(id: string): void {
    if (draft.correctOptionIds.includes(id)) {
      draft.correctOptionIds = draft.correctOptionIds.filter((x) => x !== id)
    } else {
      draft.correctOptionIds = [...draft.correctOptionIds, id]
    }
  }

  function addLeftItem(): void {
    const nextNum = draft.leftItems.length + 1
    const id = draft.leftItems.some((l) => l.id === `l${nextNum}`) ? `l_${Date.now()}` : `l${nextNum}`
    draft.leftItems.push({ id, text: '' })
    const fallbackRight = draft.rightItems[draft.leftItems.length - 1] ?? draft.rightItems[0]
    if (fallbackRight) {
      draft.pairs[id] = fallbackRight.id
    }
  }

  function removeLeftItem(leftId: string): void {
    if (draft.leftItems.length <= 1) return
    draft.leftItems = draft.leftItems.filter((item) => item.id !== leftId)
    const nextPairs = { ...draft.pairs }
    delete nextPairs[leftId]
    draft.pairs = nextPairs
  }

  function addRightItem(): void {
    const nextNum = draft.rightItems.length + 1
    const id = draft.rightItems.some((r) => r.id === `r${nextNum}`) ? `r_${Date.now()}` : `r${nextNum}`
    draft.rightItems.push({ id, text: '' })
  }

  function removeRightItem(rightId: string): void {
    if (draft.rightItems.length <= 1) return
    const remaining = draft.rightItems.filter((item) => item.id !== rightId)
    draft.rightItems = remaining
    const fallbackId = remaining[0]?.id ?? ''
    const nextPairs: Record<string, string> = { ...draft.pairs }
    for (const [lId, mappedR] of Object.entries(nextPairs)) {
      if (mappedR === rightId) {
        if (fallbackId) nextPairs[lId] = fallbackId
        else delete nextPairs[lId]
      }
    }
    draft.pairs = nextPairs
  }

  function buildQuestionInput(): { questionId: string | null; input: QuestionInput } {
    let content: QuestionContent
    let answerSchema: AnswerSchema

    if (draft.type === 'single_choice') {
      content = {
        text: draft.text,
        media: draft.media.length > 0 ? draft.media : undefined,
        options: draft.options,
      }
      answerSchema = { correctOptionId: draft.correctOptionId }
    } else if (draft.type === 'multiple_choice') {
      content = {
        text: draft.text,
        media: draft.media.length > 0 ? draft.media : undefined,
        options: draft.options,
      }
      answerSchema = { correctOptionIds: draft.correctOptionIds }
    } else if (draft.type === 'true_false') {
      content = {
        text: draft.text,
        media: draft.media.length > 0 ? draft.media : undefined,
      }
      answerSchema = { correctValue: draft.correctValue }
    } else if (draft.type === 'short_answer') {
      content = {
        text: draft.text,
        media: draft.media.length > 0 ? draft.media : undefined,
        placeholder: draft.placeholder || undefined,
      }
      answerSchema = {
        acceptedAnswers: splitLines(draft.shortAcceptedText, draft.trimWhitespace),
        caseSensitive: draft.caseSensitive,
        trimWhitespace: draft.trimWhitespace,
        matchMode: draft.matchMode,
      }
    } else if (draft.type === 'fill_blank') {
      const blanks: Record<string, FillBlankAnswerEntry> = {}
      for (const id of draft.blankIds) {
        blanks[id] = {
          acceptedAnswers: splitLines(draft.blankAnswersText[id] ?? '', draft.blankTrimWhitespace[id] ?? true),
          caseSensitive: Boolean(draft.blankCaseSensitive[id]),
          trimWhitespace: draft.blankTrimWhitespace[id] ?? true,
        }
      }
      content = {
        template: draft.template,
        text: draft.text || undefined,
        media: draft.media.length > 0 ? draft.media : undefined,
      }
      answerSchema = { blanks }
    } else {
      content = {
        text: draft.text,
        media: draft.media.length > 0 ? draft.media : undefined,
        leftItems: draft.leftItems,
        rightItems: draft.rightItems,
      }
      answerSchema = { pairs: { ...draft.pairs } }
    }

    return {
      questionId: draft.questionId,
      input: {
        topicId: draft.topicId || undefined,
        type: draft.type,
        content,
        answerSchema,
        settings: {
          difficulty: draft.difficulty,
          basePoints: Number(draft.basePoints) || 100,
          timeLimit: Number(draft.timeLimit) || 30,
          partialCredit: draft.partialCredit,
        },
        explanation: draft.explanation,
      },
    }
  }

  return {
    draft,
    addOption,
    removeOption,
    toggleCorrectMulti,
    addLeftItem,
    removeLeftItem,
    addRightItem,
    removeRightItem,
    buildQuestionInput,
  }
}

export type QuestionDraftReturn = ReturnType<typeof useQuestionDraft> & { saving?: Ref<boolean> }

