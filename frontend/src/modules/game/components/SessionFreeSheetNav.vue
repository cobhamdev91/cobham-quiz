<script setup lang="ts">
import { Button } from '@cobham/ui-vue'
import { Bookmark } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { GameQuestionDTO, GameSessionSnapshot, QuestionSubmission } from '@/shared/types/index'

const props = defineProps<{
  session: GameSessionSnapshot
  activeSheetIndex: number
  draftedQuestionCount: number
  draftStatusLabel: string
  localDrafts: Record<string, QuestionSubmission>
  flaggedQuestions: Record<string, boolean>
}>()

const emit = defineEmits<{
  selectQuestion: [index: number]
}>()

function buttonVariant(qItem: GameQuestionDTO, idx: number): 'info' | 'primary' | 'danger' | 'warn' | 'secondary' {
  if (idx === props.activeSheetIndex) {
    return 'info'
  }
  const checked = props.session.checkedFeedback?.[qItem.id]
  if (checked?.evaluation.isCorrect) {
    return 'primary'
  }
  if (checked) {
    return 'danger'
  }
  if (props.localDrafts[qItem.id] || props.session.drafts?.[qItem.id]) {
    return 'warn'
  }
  return 'secondary'
}
</script>

<template>
  <section class="cb-panel space-y-2.5 p-3.5 sm:p-4">
    <div class="flex flex-wrap items-center justify-between gap-2 text-xs font-bold text-[var(--cb-text)]">
      <span>
        {{ t('game.hud.freeSheetGridTitle', { drafted: draftedQuestionCount, total: session.totalQuestions }) }}
      </span>
      <span v-if="draftStatusLabel" class="cb-mono text-[var(--cb-primary-fg)]">
        {{ draftStatusLabel }}
      </span>
    </div>

    <div data-testid="freesheet-grid-scroll" class="cb-scroll flex max-h-36 flex-wrap gap-1.5 overflow-y-auto pr-1">
      <Button
        v-for="(qItem, idx) in session.questions"
        :key="qItem.id"
        :data-test="`sheet-nav-${idx}`"
        :variant="buttonVariant(qItem, idx)"
        size="xs"
        class="cb-mono min-h-10 min-w-10 px-2.5 py-1 text-xs"
        @click="emit('selectQuestion', idx)"
      >
        <span>{{ idx + 1 }}</span>
        <Bookmark
          v-if="qItem.sourceQuestionId && flaggedQuestions[qItem.sourceQuestionId]"
          class="h-3 w-3"
          aria-hidden="true"
        />
      </Button>
    </div>
  </section>
</template>
