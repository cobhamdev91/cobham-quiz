<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { Badge, Button, Card } from '@cobham/ui-vue'
import { Copy, FileEdit, Layers, Play, Users } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { QuizSummary } from '@/shared/types/quiz'

const props = withDefaults(
  defineProps<{
    quiz: QuizSummary
    layout?: 'grid' | 'list'
    canPlay?: boolean
    canHost?: boolean
    canEdit?: boolean
    canDuplicate?: boolean
    cloning?: boolean
  }>(),
  {
    layout: 'grid',
    canPlay: true,
    canHost: false,
    canEdit: false,
    canDuplicate: false,
    cloning: false,
  },
)

const emit = defineEmits<{
  host: [quiz: QuizSummary]
  duplicate: [quiz: QuizSummary]
}>()

const statusBadgeVariant = computed<'primary' | 'warn' | 'neutral'>(() => {
  if (props.quiz.status === 'published') return 'primary'
  if (props.quiz.status === 'draft') return 'warn'
  return 'neutral'
})

const statusLabel = computed(() => {
  if (props.quiz.status === 'published') return t('home.status.published')
  if (props.quiz.status === 'draft') return t('home.status.draft')
  return props.quiz.status
})
</script>

<template>
  <Card
    interactive
    flush
    :data-testid="`quiz-card-${quiz.id}`"
  >
    <div
      class="flex h-full gap-4 p-4"
      :class="layout === 'list' ? 'flex-col sm:flex-row sm:items-center sm:justify-between' : 'flex-col justify-between'"
    >
      <div class="min-w-0 flex-1 space-y-2">
        <div class="flex flex-wrap items-center gap-1.5">
          <Badge variant="info">{{ quiz.categoryName || quiz.categorySlug }}</Badge>
          <Badge :variant="statusBadgeVariant">{{ statusLabel }}</Badge>
          <Badge variant="neutral" class="cb-mono">
            <Layers class="h-3 w-3" aria-hidden="true" />
            {{ t('home.questionsCountLabel', { count: quiz.questionCount }) }}
          </Badge>
        </div>

        <div>
          <RouterLink
            :to="`/quizzes/${quiz.id}`"
            class="text-base font-extrabold text-[var(--cb-text)] hover:text-[var(--cb-info-fg)]"
          >
            {{ quiz.title }}
          </RouterLink>
          <p v-if="quiz.description" class="mt-1 line-clamp-2 text-xs leading-relaxed text-[var(--cb-muted)]">
            {{ quiz.description }}
          </p>
        </div>

        <div v-if="quiz.tags?.length" class="flex flex-wrap gap-1.5">
          <span
            v-for="tag in quiz.tags.slice(0, 4)"
            :key="tag"
            class="border border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] px-1.5 py-0.5 text-[11px] font-semibold text-[var(--cb-muted)]"
          >
            #{{ tag }}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <RouterLink
          v-if="canPlay"
          :to="`/play/${quiz.id}`"
          class="cb-btn cb-btn-sm cb-btn-primary text-xs"
        >
          <Play class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('home.playSoloBtn') }}</span>
        </RouterLink>

        <Button
          v-if="canHost"
          variant="info"
          size="sm"
          @click="emit('host', quiz)"
        >
          <Users class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('home.hostRoomBtn') }}</span>
        </Button>

        <RouterLink
          v-if="canEdit"
          :to="`/quizzes/${quiz.id}/edit`"
          class="cb-btn cb-btn-sm cb-btn-secondary text-xs"
        >
          <FileEdit class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('home.editQuizBtn') }}</span>
        </RouterLink>

        <Button
          v-if="canDuplicate"
          variant="ghost"
          size="sm"
          :disabled="cloning"
          @click="emit('duplicate', quiz)"
        >
          <Copy class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('home.duplicateQuizBtn') }}</span>
        </Button>
      </div>
    </div>
  </Card>
</template>
