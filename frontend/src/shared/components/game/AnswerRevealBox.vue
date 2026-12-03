<script setup lang="ts">
import { computed } from 'vue'
import { Badge } from '@cobham/ui-vue'
import { CheckCircle2 } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type {
  AnswerSchema,
  ChoiceQuestionContent,
  MatchingContent,
  QuestionContent,
  QuestionSubmission,
  QuestionType,
} from '@/shared/types/index'

const props = withDefaults(
  defineProps<{
    type: QuestionType
    content: QuestionContent
    answerSchema: AnswerSchema
    submission?: QuestionSubmission
    showUserAnswer?: boolean
  }>(),
  {
    submission: undefined,
    showUserAnswer: false,
  },
)

interface MatchingPairLine {
  left: string
  right: string
}

const correctTextSummary = computed<string>(() => {
  const s = props.answerSchema as Record<string, unknown>
  switch (props.type) {
    case 'single_choice': {
      const opts = (props.content as ChoiceQuestionContent).options ?? []
      const cid = String(s.correctOptionId ?? '')
      const found = opts.find((o) => o.id === cid)
      return found?.text ?? cid
    }
    case 'multiple_choice': {
      const opts = (props.content as ChoiceQuestionContent).options ?? []
      const ids = Array.isArray(s.correctOptionIds) ? s.correctOptionIds.map(String) : []
      return ids.map((id) => opts.find((o) => o.id === id)?.text ?? id).join(', ')
    }
    case 'true_false': {
      return s.correctValue === true ? t('game.reveal.trueVal') : t('game.reveal.falseVal')
    }
    case 'short_answer': {
      const arr = Array.isArray(s.acceptedAnswers) ? s.acceptedAnswers.map(String) : []
      return arr.join(' / ')
    }
    case 'fill_blank': {
      const blanks = (s.blanks as Record<string, { acceptedAnswers?: string[] }> | undefined) ?? {}
      return Object.entries(blanks)
        .map(([k, v]) => `${k}: ${(v.acceptedAnswers ?? []).join(' / ')}`)
        .join(' · ')
    }
    case 'matching': {
      return ''
    }
    default:
      return ''
  }
})

const matchingLines = computed<MatchingPairLine[]>(() => {
  if (props.type !== 'matching') {
    return []
  }
  const mc = props.content as MatchingContent
  const pairs = (props.answerSchema as { pairs?: Record<string, string> }).pairs ?? {}
  const leftMap = new Map((mc.leftItems ?? []).map((item) => [item.id, item.text]))
  const rightMap = new Map((mc.rightItems ?? []).map((item) => [item.id, item.text]))
  return Object.entries(pairs).map(([lId, rId]) => ({
    left: leftMap.get(lId) ?? lId,
    right: rightMap.get(rId) ?? rId,
  }))
})

const userSubmissionText = computed<string>(() => {
  if (!props.showUserAnswer || !props.submission) {
    return ''
  }
  const sub = props.submission as Record<string, unknown>
  switch (props.type) {
    case 'single_choice': {
      const opts = (props.content as ChoiceQuestionContent).options ?? []
      const sid = String(sub.selectedOptionId ?? '')
      if (!sid) return t('game.reveal.emptyAnswer')
      return opts.find((o) => o.id === sid)?.text ?? sid
    }
    case 'multiple_choice': {
      const opts = (props.content as ChoiceQuestionContent).options ?? []
      const ids = Array.isArray(sub.selectedOptionIds) ? sub.selectedOptionIds.map(String) : []
      if (ids.length === 0) return t('game.reveal.emptyAnswer')
      return ids.map((id) => opts.find((o) => o.id === id)?.text ?? id).join(', ')
    }
    case 'true_false': {
      if (typeof sub.value !== 'boolean') return t('game.reveal.emptyAnswer')
      return sub.value ? t('game.reveal.trueVal') : t('game.reveal.falseVal')
    }
    case 'short_answer': {
      const val = String(sub.text ?? '').trim()
      return val || t('game.reveal.emptyAnswer')
    }
    case 'fill_blank': {
      const blanks = (sub.blanks as Record<string, string> | undefined) ?? {}
      const entries = Object.entries(blanks)
      if (entries.length === 0) return t('game.reveal.emptyAnswer')
      return entries.map(([k, v]) => `${k}: ${v || '—'}`).join(' · ')
    }
    case 'matching': {
      const mc = props.content as MatchingContent
      const pairs = (sub.pairs as Record<string, string> | undefined) ?? {}
      const entries = Object.entries(pairs)
      if (entries.length === 0) return t('game.reveal.emptyAnswer')
      const leftMap = new Map((mc.leftItems ?? []).map((item) => [item.id, item.text]))
      const rightMap = new Map((mc.rightItems ?? []).map((item) => [item.id, item.text]))
      return entries.map(([lId, rId]) => `${leftMap.get(lId) ?? lId} → ${rightMap.get(rId) ?? rId}`).join(' · ')
    }
    default:
      return ''
  }
})
</script>

<template>
  <div data-test="answer-reveal-box" class="cb-panel space-y-2.5 px-4 py-3 text-xs">
    <div v-if="showUserAnswer" class="border-b border-[var(--cb-border-steel)] pb-2 text-[var(--cb-muted)]">
      <span class="font-bold text-[var(--cb-text)]">{{ t('game.reveal.yourAnswerLabel') }} </span>
      <span>{{ userSubmissionText || t('game.reveal.emptyAnswer') }}</span>
    </div>

    <div class="flex flex-wrap items-start gap-2">
      <CheckCircle2 class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-primary-fg)]" :stroke-width="2.25" aria-hidden="true" />
      <div class="space-y-1">
        <p class="font-bold text-[var(--cb-primary-fg)]">{{ t('game.reveal.title') }}</p>
        <p v-if="matchingLines.length === 0" class="text-sm font-semibold text-[var(--cb-text)]">
          {{ correctTextSummary }}
        </p>
        <ul v-else class="space-y-1 text-xs font-semibold text-[var(--cb-text)]">
          <li v-for="(pair, idx) in matchingLines" :key="idx" class="flex flex-wrap items-center gap-1.5">
            <Badge variant="neutral">{{ pair.left }}</Badge>
            <span class="text-[var(--cb-muted)]">{{ t('game.reveal.pairArrow') }}</span>
            <Badge variant="primary">{{ pair.right }}</Badge>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

