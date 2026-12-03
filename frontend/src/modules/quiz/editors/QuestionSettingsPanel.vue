<script setup lang="ts">
import { Button } from '@cobham/ui-vue'
import { Save, Trash2 } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { QuestionType } from '@/shared/types/index'

const props = defineProps<{
  questionId: string | null
  type: QuestionType
  difficulty: string
  basePoints: number
  timeLimit: number
  partialCredit: boolean
  explanation: string
  saving: boolean
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:difficulty': [value: string]
  'update:basePoints': [value: number]
  'update:timeLimit': [value: number]
  'update:partialCredit': [value: boolean]
  'update:explanation': [value: string]
  delete: [id: string]
}>()
</script>

<template>
  <div class="space-y-4">
    <div class="grid gap-3 sm:grid-cols-3 xl:grid-cols-2">
      <div class="xl:col-span-2">
        <label for="q-diff" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
          {{ t('builder.difficultyLabel') }}
        </label>
        <select
          id="q-diff"
          :value="props.difficulty"
          class="cb-select"
          @change="emit('update:difficulty', ($event.target as HTMLSelectElement).value)"
        >
          <option value="easy">{{ t('builder.difficulty.easy') }}</option>
          <option value="medium">{{ t('builder.difficulty.medium') }}</option>
          <option value="hard">{{ t('builder.difficulty.hard') }}</option>
        </select>
      </div>
      <div>
        <label for="q-pts" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
          {{ t('builder.pointsLabel') }}
        </label>
        <input
          id="q-pts"
          :value="props.basePoints"
          type="number"
          min="10"
          class="cb-input cb-mono"
          @input="emit('update:basePoints', Number(($event.target as HTMLInputElement).value))"
        />
      </div>
      <div>
        <label for="q-time" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
          {{ t('builder.timeLimitLabel') }}
        </label>
        <input
          id="q-time"
          :value="props.timeLimit"
          type="number"
          min="5"
          class="cb-input cb-mono"
          @input="emit('update:timeLimit', Number(($event.target as HTMLInputElement).value))"
        />
      </div>
    </div>

    <label
      v-if="props.type === 'multiple_choice' || props.type === 'fill_blank' || props.type === 'matching'"
      class="flex min-h-10 items-center gap-2 text-xs font-semibold text-[var(--cb-text)]"
    >
      <input
        type="checkbox"
        :checked="props.partialCredit"
        class="h-4 w-4 accent-[var(--cb-info-solid)]"
        @change="emit('update:partialCredit', ($event.target as HTMLInputElement).checked)"
      />
      <span>{{ t('builder.partialCreditLabel') }}</span>
    </label>

    <div>
      <label for="q-exp" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
        {{ t('builder.questionExplanationLabel') }}
      </label>
      <textarea
        id="q-exp"
        :value="props.explanation"
        rows="2"
        class="cb-textarea"
        @input="emit('update:explanation', ($event.target as HTMLTextAreaElement).value)"
      />
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[var(--cb-border-steel)] pt-4">
      <Button
        v-if="props.questionId"
        variant="danger"
        :disabled="props.saving || props.disabled"
        class="min-h-11"
        @click="emit('delete', props.questionId)"
      >
        <Trash2 class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('builder.deleteQuestionBtn') }}</span>
      </Button>

      <Button
        type="submit"
        data-test="save-question-btn"
        variant="primary"
        :disabled="props.saving || props.disabled"
        class="ml-auto min-h-11 px-5"
      >
        <Save class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('builder.saveQuestionBtn') }}</span>
      </Button>
    </div>
  </div>
</template>

