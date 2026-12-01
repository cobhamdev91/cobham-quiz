<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { Plus, Save, Trash2 } from 'lucide-vue-next'
import MediaUploader from './MediaUploader.vue'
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
  TopicItem,
} from '@/shared/types/api'

const props = defineProps<{
  question: EditorQuestionItem | null
  topics: TopicItem[]
  saving: boolean
  disabled?: boolean
}>()

const emit = defineEmits<{
  save: [payload: { questionId: string | null; input: QuestionInput }]
  delete: [questionId: string]
}>()

const QUESTION_TYPES: QuestionType[] = [
  'single_choice',
  'multiple_choice',
  'true_false',
  'short_answer',
  'fill_blank',
  'matching',
]

const draft = reactive({
  questionId: null as string | null,
  type: 'single_choice' as QuestionType,
  topicId: '' as string,
  text: '',
  media: [] as MediaRef[],
  explanation: '',
  difficulty: 'medium',
  basePoints: 100,
  timeLimit: 30,
  partialCredit: false,

  // single_choice & multiple_choice
  options: [
    { id: 'a', text: t('builder.defaultOptionA') },
    { id: 'b', text: t('builder.defaultOptionB') },
  ] as ChoiceOption[],
  correctOptionId: 'a',
  correctOptionIds: ['a'] as string[],

  // true_false
  correctValue: true,

  // short_answer
  placeholder: '',
  shortAcceptedText: '',
  caseSensitive: false,
  trimWhitespace: true,
  matchMode: 'exact' as 'exact' | 'contains',

  // fill_blank
  template: t('builder.defaultFillTemplate'),
  blankIds: ['blank_1'] as string[],
  blankAnswersText: { blank_1: '' } as Record<string, string>,
  blankCaseSensitive: { blank_1: false } as Record<string, boolean>,
  blankTrimWhitespace: { blank_1: true } as Record<string, boolean>,

  // matching
  leftItems: [
    { id: 'l1', text: t('builder.defaultLeft1') },
    { id: 'l2', text: t('builder.defaultLeft2') },
  ] as MatchingItem[],
  rightItems: [
    { id: 'r1', text: t('builder.defaultRight1') },
    { id: 'r2', text: t('builder.defaultRight2') },
  ] as MatchingItem[],
  pairs: { l1: 'r1', l2: 'r2' } as Record<string, string>,
})

function extractBlankIds(tmpl: string): string[] {
  const ids: string[] = []
  const re = /\{\{([a-zA-Z0-9_-]+)\}\}/g
  for (const m of tmpl.matchAll(re)) {
    const id = m[1]
    if (id && !ids.includes(id)) {
      ids.push(id)
    }
  }
  return ids
}

function resetDraft(q: EditorQuestionItem | null): void {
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
    draft.blankIds = extractBlankIds(draft.template)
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

watch(
  () => props.question,
  (q) => resetDraft(q),
  { immediate: true },
)

watch(
  () => draft.template,
  (tmpl) => {
    if (draft.type !== 'fill_blank') {
      return
    }
    const ids = extractBlankIds(tmpl)
    draft.blankIds = ids
    for (const id of ids) {
      if (!(id in draft.blankAnswersText)) {
        draft.blankAnswersText[id] = ''
      }
      if (!(id in draft.blankCaseSensitive)) {
        draft.blankCaseSensitive[id] = false
      }
      if (!(id in draft.blankTrimWhitespace)) {
        draft.blankTrimWhitespace[id] = true
      }
    }
  },
)

const isChoiceType = computed(() => draft.type === 'single_choice' || draft.type === 'multiple_choice')

function addOption(): void {
  const nextChar = String.fromCharCode(97 + draft.options.length)
  const id = draft.options.some((o) => o.id === nextChar) ? `opt_${draft.options.length + 1}` : nextChar
  draft.options.push({ id, text: '' })
}

function removeOption(idx: number): void {
  if (draft.options.length <= 2) {
    return
  }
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
  const id = `l${draft.leftItems.length + 1}`
  draft.leftItems.push({ id, text: '' })
  if (draft.rightItems[draft.leftItems.length - 1]) {
    draft.pairs[id] = draft.rightItems[draft.leftItems.length - 1]!.id
  } else if (draft.rightItems[0]) {
    draft.pairs[id] = draft.rightItems[0].id
  }
}

function addRightItem(): void {
  const id = `r${draft.rightItems.length + 1}`
  draft.rightItems.push({ id, text: '' })
}

function splitLines(raw: string, trimEach = true): string[] {
  const lines = raw.split('\n')
  return trimEach ? lines.map((line) => line.trim()).filter(Boolean) : lines.filter((line) => line.length > 0)
}

function handleSubmit(): void {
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

  emit('save', {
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
  })
}
</script>

<template>
  <form
    data-test="question-form"
    class="gba-panel space-y-5 p-5"
    @submit.prevent="handleSubmit"
  >
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label for="q-type" class="mb-1 block text-xs font-bold text-[#1E293B]">
          {{ t('builder.questionTypeLabel') }}
        </label>
        <select
          id="q-type"
          v-model="draft.type"
          data-test="question-type-select"
          :disabled="disabled"
          class="gba-select"
        >
          <option v-for="qt in QUESTION_TYPES" :key="qt" :value="qt">
            {{ t(`question.type.${qt}`) }}
          </option>
        </select>
      </div>

      <div>
        <label for="q-topic" class="mb-1 block text-xs font-bold text-[#1E293B]">
          {{ t('builder.questionTopicLabel') }}
        </label>
        <select
          id="q-topic"
          v-model="draft.topicId"
          :disabled="disabled"
          class="gba-select"
        >
          <option value="">{{ t('builder.noTopicOption') }}</option>
          <option v-for="tp in topics" :key="tp.id" :value="tp.id">{{ tp.title }}</option>
        </select>
      </div>
    </div>

    <div v-if="draft.type === 'fill_blank'" class="space-y-1.5">
      <label for="q-template" class="block text-xs font-bold text-[#1E293B]">
        {{ t('builder.questionTemplateLabel') }}
      </label>
      <textarea
        id="q-template"
        v-model="draft.template"
        data-test="fill-template-input"
        rows="3"
        :disabled="disabled"
        class="gba-textarea"
      />
      <p class="text-xs font-medium text-[#475569]">{{ t('builder.questionTemplateHint') }}</p>
    </div>

    <div v-else class="space-y-1.5">
      <label for="q-stem" class="block text-xs font-bold text-[#1E293B]">
        {{ t('builder.questionTextLabel') }}
      </label>
      <textarea
        id="q-stem"
        v-model="draft.text"
        data-test="question-text-input"
        rows="3"
        :disabled="disabled"
        class="gba-textarea"
      />
    </div>

    <MediaUploader v-model="draft.media" :disabled="disabled" />

    <!-- single_choice & multiple_choice -->
    <div v-if="isChoiceType" class="gba-panel-muted space-y-3 p-4">
      <div class="flex items-center justify-between gap-2">
        <span class="font-pixel text-base font-bold text-[#1E293B]">{{ t('builder.optionsTitle') }}</span>
        <button
          type="button"
          class="gba-btn gba-btn-secondary gba-btn-compact px-3 py-1.5"
          @click="addOption"
        >
          <Plus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('builder.addOptionBtn') }}</span>
        </button>
      </div>

      <div v-for="(opt, idx) in draft.options" :key="opt.id" class="flex flex-wrap items-center gap-2 sm:flex-nowrap">
        <input
          v-if="draft.type === 'single_choice'"
          v-model="draft.correctOptionId"
          type="radio"
          name="singleCorrect"
          :value="opt.id"
          class="h-5 w-5 accent-[#2563EB]"
        />
        <input
          v-else
          type="checkbox"
          :checked="draft.correctOptionIds.includes(opt.id)"
          class="h-5 w-5 accent-[#2563EB]"
          @change="toggleCorrectMulti(opt.id)"
        />
        <span class="gba-badge gba-badge-neutral w-9 justify-center font-pixel uppercase">
          {{ opt.id }}
        </span>
        <input
          v-model="opt.text"
          type="text"
          class="gba-input min-w-0 flex-1"
        />
        <button
          type="button"
          :disabled="draft.options.length <= 2"
          class="gba-btn gba-btn-ghost gba-btn-compact px-3 py-1.5 text-[#991B1B]"
          @click="removeOption(idx)"
        >
          {{ t('builder.removeOptionBtn') }}
        </button>
      </div>
    </div>

    <!-- true_false -->
    <div v-else-if="draft.type === 'true_false'" class="gba-panel-muted flex flex-wrap gap-4 p-4">
      <label class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-[#1E293B] bg-[#FFFDF5] px-4 py-2 text-sm font-semibold text-[#1E293B]">
        <input v-model="draft.correctValue" type="radio" :value="true" class="h-5 w-5 accent-[#15803D]" />
        <span>{{ t('question.renderer.trueLabel') }}</span>
      </label>
      <label class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-[#1E293B] bg-[#FFFDF5] px-4 py-2 text-sm font-semibold text-[#1E293B]">
        <input v-model="draft.correctValue" type="radio" :value="false" class="h-5 w-5 accent-[#DC2626]" />
        <span>{{ t('question.renderer.falseLabel') }}</span>
      </label>
    </div>

    <!-- short_answer -->
    <div v-else-if="draft.type === 'short_answer'" class="gba-panel-muted space-y-3 p-4">
      <div>
        <label for="sa-placeholder" class="mb-1 block text-xs font-bold text-[#1E293B]">
          {{ t('builder.questionPlaceholderLabel') }}
        </label>
        <input
          id="sa-placeholder"
          v-model="draft.placeholder"
          type="text"
          class="gba-input"
        />
      </div>
      <div>
        <label for="sa-accepted" class="mb-1 block text-xs font-bold text-[#1E293B]">
          {{ t('builder.acceptedAnswersLabel') }}
        </label>
        <textarea
          id="sa-accepted"
          v-model="draft.shortAcceptedText"
          rows="3"
          class="gba-textarea"
        />
      </div>
      <div class="flex flex-wrap items-center gap-4 text-xs font-semibold text-[#1E293B]">
        <label class="flex min-h-11 items-center gap-2">
          <input v-model="draft.caseSensitive" type="checkbox" class="h-5 w-5 accent-[#2563EB]" />
          <span>{{ t('builder.caseSensitiveLabel') }}</span>
        </label>
        <label class="flex min-h-11 items-center gap-2">
          <input v-model="draft.trimWhitespace" type="checkbox" class="h-5 w-5 accent-[#2563EB]" />
          <span>{{ t('builder.trimWhitespaceLabel') }}</span>
        </label>
        <select v-model="draft.matchMode" class="gba-select w-auto min-w-44 text-xs">
          <option value="exact">{{ t('builder.matchMode.exact') }}</option>
          <option value="contains">{{ t('builder.matchMode.contains') }}</option>
        </select>
      </div>
    </div>

    <!-- fill_blank -->
    <div v-else-if="draft.type === 'fill_blank'" class="gba-panel-muted space-y-3 p-4">
      <div v-for="bid in draft.blankIds" :key="bid" class="space-y-2 border-2 border-[#1E293B] bg-[#FFFDF5] p-3">
        <div class="flex items-center justify-between gap-2">
          <span class="gba-badge gba-badge-gold font-mono text-xs">{{ bid }}</span>
          <label class="flex min-h-11 items-center gap-1.5 text-xs font-semibold text-[#1E293B]">
            <input v-model="draft.blankCaseSensitive[bid]" type="checkbox" class="h-5 w-5 accent-[#2563EB]" />
            <span>{{ t('builder.caseSensitiveLabel') }}</span>
          </label>
        </div>
        <textarea
          v-model="draft.blankAnswersText[bid]"
          :data-blank-id="bid"
          :data-test="`fill-blank-answer-${bid}`"
          rows="2"
          :placeholder="t('builder.acceptedAnswersLabel')"
          class="gba-textarea"
        />
      </div>
    </div>

    <!-- matching -->
    <div v-else-if="draft.type === 'matching'" class="gba-panel-muted grid gap-4 p-4 md:grid-cols-2">
      <div class="space-y-2.5">
        <div class="flex items-center justify-between">
          <span class="font-pixel text-base font-bold text-[#1E293B]">{{ t('builder.leftItemsTitle') }}</span>
          <button type="button" class="gba-btn gba-btn-secondary gba-btn-compact px-2.5 py-1" @click="addLeftItem">
            + {{ t('builder.addLeftItemBtn') }}
          </button>
        </div>
        <div v-for="left in draft.leftItems" :key="left.id" class="space-y-2 border-2 border-[#1E293B] bg-[#FFFDF5] p-2.5">
          <input v-model="left.text" type="text" class="gba-input min-w-0" />
          <div class="flex items-center gap-2 text-xs">
            <span class="shrink-0 font-semibold text-[#475569]">{{ t('builder.correctRightLabel') }}</span>
            <select v-model="draft.pairs[left.id]" class="gba-select min-w-0 flex-1 text-xs">
              <option v-for="r in draft.rightItems" :key="r.id" :value="r.id">
                {{ r.id }} · {{ r.text }}
              </option>
            </select>
          </div>
        </div>
      </div>

      <div class="space-y-2.5">
        <div class="flex items-center justify-between">
          <span class="font-pixel text-base font-bold text-[#1E293B]">{{ t('builder.rightItemsTitle') }}</span>
          <button type="button" class="gba-btn gba-btn-secondary gba-btn-compact px-2.5 py-1" @click="addRightItem">
            + {{ t('builder.addRightItemBtn') }}
          </button>
        </div>
        <div v-for="right in draft.rightItems" :key="right.id" class="flex items-center gap-2">
          <span class="gba-badge gba-badge-neutral w-10 justify-center font-mono">{{ right.id }}</span>
          <input v-model="right.text" type="text" class="gba-input min-w-0 flex-1" />
        </div>
      </div>
    </div>

    <!-- Settings & explanation -->
    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label for="q-diff" class="mb-1 block text-xs font-bold text-[#1E293B]">{{ t('builder.difficultyLabel') }}</label>
        <select id="q-diff" v-model="draft.difficulty" class="gba-select">
          <option value="easy">{{ t('builder.difficulty.easy') }}</option>
          <option value="medium">{{ t('builder.difficulty.medium') }}</option>
          <option value="hard">{{ t('builder.difficulty.hard') }}</option>
        </select>
      </div>
      <div>
        <label for="q-pts" class="mb-1 block text-xs font-bold text-[#1E293B]">{{ t('builder.pointsLabel') }}</label>
        <input id="q-pts" v-model.number="draft.basePoints" type="number" min="10" class="gba-input" />
      </div>
      <div>
        <label for="q-time" class="mb-1 block text-xs font-bold text-[#1E293B]">{{ t('builder.timeLimitLabel') }}</label>
        <input id="q-time" v-model.number="draft.timeLimit" type="number" min="5" class="gba-input" />
      </div>
    </div>

    <label
      v-if="draft.type === 'multiple_choice' || draft.type === 'fill_blank' || draft.type === 'matching'"
      class="flex min-h-11 items-center gap-2 text-xs font-semibold text-[#1E293B]"
    >
      <input v-model="draft.partialCredit" type="checkbox" class="h-5 w-5 accent-[#2563EB]" />
      <span>{{ t('builder.partialCreditLabel') }}</span>
    </label>

    <div>
      <label for="q-exp" class="mb-1 block text-xs font-bold text-[#1E293B]">
        {{ t('builder.questionExplanationLabel') }}
      </label>
      <textarea
        id="q-exp"
        v-model="draft.explanation"
        rows="2"
        class="gba-textarea"
      />
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-4">
      <button
        v-if="draft.questionId"
        type="button"
        :disabled="saving || disabled"
        class="gba-btn gba-btn-danger gba-btn-compact px-4 py-2"
        @click="emit('delete', draft.questionId)"
      >
        <Trash2 class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('builder.deleteQuestionBtn') }}</span>
      </button>

      <button
        type="submit"
        data-test="save-question-btn"
        :disabled="saving || disabled"
        class="gba-btn gba-btn-primary ml-auto px-5 py-2"
      >
        <Save class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('builder.saveQuestionBtn') }}</span>
      </button>
    </div>
  </form>
</template>
