<script setup lang="ts">
import { computed } from 'vue'
import MediaUploader from './MediaUploader.vue'
import ChoiceOptionsEditor from './editors/ChoiceOptionsEditor.vue'
import TrueFalseEditor from './editors/TrueFalseEditor.vue'
import ShortAnswerEditor from './editors/ShortAnswerEditor.vue'
import FillBlankEditor from './editors/FillBlankEditor.vue'
import MatchingEditor from './editors/MatchingEditor.vue'
import QuestionSettingsPanel from './editors/QuestionSettingsPanel.vue'
import { useQuestionDraft } from './composables/useQuestionDraft'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem, QuestionInput, QuestionType, TopicItem } from '@/shared/types/index'

const QUESTION_TYPES: QuestionType[] = [
  'single_choice',
  'multiple_choice',
  'true_false',
  'short_answer',
  'fill_blank',
  'matching',
]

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

const {
  draft,
  addOption,
  removeOption,
  toggleCorrectMulti,
  addLeftItem,
  removeLeftItem,
  addRightItem,
  removeRightItem,
  buildQuestionInput,
} = useQuestionDraft(() => props.question)

const isChoiceType = computed(() => draft.type === 'single_choice' || draft.type === 'multiple_choice')

function updateOptionText(optionId: string, text: string): void {
  const opt = draft.options.find((o) => o.id === optionId)
  if (opt) opt.text = text
}

function updateMatchingLeftText(leftId: string, text: string): void {
  const item = draft.leftItems.find((l) => l.id === leftId)
  if (item) item.text = text
}

function updateMatchingRightText(rightId: string, text: string): void {
  const item = draft.rightItems.find((r) => r.id === rightId)
  if (item) item.text = text
}

function updateMatchingPair(leftId: string, rightId: string): void {
  draft.pairs[leftId] = rightId
}

function handleSubmit(): void {
  emit('save', buildQuestionInput())
}
</script>

<template>
  <form data-test="question-form" class="cb-panel p-5" @submit.prevent="handleSubmit">
    <div class="grid grid-cols-1 gap-5 xl:grid-cols-12 xl:items-start">
      <div class="min-w-0 space-y-5 xl:col-span-8">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div class="min-w-0">
            <label for="q-type" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
              {{ t('builder.questionTypeLabel') }}
            </label>
            <select
              id="q-type"
              v-model="draft.type"
              data-test="question-type-select"
              :disabled="disabled"
              class="cb-select"
            >
              <option v-for="qt in QUESTION_TYPES" :key="qt" :value="qt">
                {{ t(`question.type.${qt}`) }}
              </option>
            </select>
          </div>

          <div class="min-w-0">
            <label for="q-topic" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
              {{ t('builder.questionTopicLabel') }}
            </label>
            <select id="q-topic" v-model="draft.topicId" :disabled="disabled" class="cb-select">
              <option value="">{{ t('builder.noTopicOption') }}</option>
              <option v-for="tp in topics" :key="tp.id" :value="tp.id">{{ tp.title }}</option>
            </select>
          </div>
        </div>

        <div v-if="draft.type === 'fill_blank'" class="space-y-1.5">
          <label for="q-template" class="block text-xs font-bold text-[var(--cb-px-muted)]">
            {{ t('builder.questionTemplateLabel') }}
          </label>
          <textarea
            id="q-template"
            v-model="draft.template"
            data-test="fill-template-input"
            rows="3"
            :disabled="disabled"
            class="cb-textarea"
          />
          <p class="text-xs font-medium text-[var(--cb-px-dim)]">{{ t('builder.questionTemplateHint') }}</p>
        </div>

        <div v-else class="space-y-1.5">
          <label for="q-stem" class="block text-xs font-bold text-[var(--cb-px-muted)]">
            {{ t('builder.questionTextLabel') }}
          </label>
          <textarea
            id="q-stem"
            v-model="draft.text"
            data-test="question-text-input"
            rows="3"
            :disabled="disabled"
            class="cb-textarea"
          />
        </div>

        <MediaUploader v-model="draft.media" :disabled="disabled" />

        <ChoiceOptionsEditor
          v-if="isChoiceType"
          :is-multiple="draft.type === 'multiple_choice'"
          :options="draft.options"
          :correct-option-id="draft.correctOptionId"
          :correct-option-ids="draft.correctOptionIds"
          @update:correct-option-id="draft.correctOptionId = $event"
          @toggle-multi="toggleCorrectMulti"
          @update-option-text="updateOptionText"
          @add="addOption"
          @remove="removeOption"
        />

        <TrueFalseEditor
          v-else-if="draft.type === 'true_false'"
          :correct-value="draft.correctValue"
          @update:correct-value="draft.correctValue = $event"
        />

        <ShortAnswerEditor
          v-else-if="draft.type === 'short_answer'"
          :placeholder="draft.placeholder"
          :accepted-text="draft.shortAcceptedText"
          :case-sensitive="draft.caseSensitive"
          :trim-whitespace="draft.trimWhitespace"
          :match-mode="draft.matchMode"
          @update:placeholder="draft.placeholder = $event"
          @update:accepted-text="draft.shortAcceptedText = $event"
          @update:case-sensitive="draft.caseSensitive = $event"
          @update:trim-whitespace="draft.trimWhitespace = $event"
          @update:match-mode="draft.matchMode = $event"
        />

        <FillBlankEditor
          v-else-if="draft.type === 'fill_blank'"
          :blank-ids="draft.blankIds"
          :answers-text="draft.blankAnswersText"
          :case-sensitive-map="draft.blankCaseSensitive"
          @update-answer="(id, val) => (draft.blankAnswersText[id] = val)"
          @update-case-sensitive="(id, checked) => (draft.blankCaseSensitive[id] = checked)"
        />

        <MatchingEditor
          v-else-if="draft.type === 'matching'"
          :left-items="draft.leftItems"
          :right-items="draft.rightItems"
          :pairs="draft.pairs"
          @add-left="addLeftItem"
          @remove-left="removeLeftItem"
          @add-right="addRightItem"
          @remove-right="removeRightItem"
          @update-left-text="updateMatchingLeftText"
          @update-right-text="updateMatchingRightText"
          @update-pair="updateMatchingPair"
        />
      </div>

      <div
        data-testid="builder-settings-panel"
        class="min-w-0 xl:sticky xl:top-0 xl:col-span-4 xl:max-h-[calc(100vh-8rem)] xl:overflow-y-auto xl:border-l-2 xl:border-[var(--cb-px-border-steel)] xl:pl-5 xl:pr-1"
      >
        <QuestionSettingsPanel
          :question-id="draft.questionId"
          :type="draft.type"
          :difficulty="draft.difficulty"
          :base-points="draft.basePoints"
          :time-limit="draft.timeLimit"
          :partial-credit="draft.partialCredit"
          :explanation="draft.explanation"
          :saving="saving"
          :disabled="disabled"
          @update:difficulty="draft.difficulty = $event"
          @update:base-points="draft.basePoints = $event"
          @update:time-limit="draft.timeLimit = $event"
          @update:partial-credit="draft.partialCredit = $event"
          @update:explanation="draft.explanation = $event"
          @delete="emit('delete', $event)"
        />
      </div>
    </div>
  </form>
</template>
