<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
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

const statusBadgeClass = computed(() => {
  if (props.quiz.status === 'published') return 'cb-badge-emerald'
  if (props.quiz.status === 'draft') return 'cb-badge-amber'
  return 'cb-badge-neutral'
})

const statusLabel = computed(() => {
  if (props.quiz.status === 'published') return t('home.status.published')
  if (props.quiz.status === 'draft') return t('home.status.draft')
  return props.quiz.status
})
</script>

<template>
  <article
    class="cb-card flex gap-4 p-4"
    :class="layout === 'list' ? 'flex-col sm:flex-row sm:items-center sm:justify-between' : 'flex-col justify-between'"
    :data-testid="`quiz-card-${quiz.id}`"
  >
    <div class="min-w-0 flex-1 space-y-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="cb-badge cb-badge-cyan">{{ quiz.categoryName || quiz.categorySlug }}</span>
        <span class="cb-badge" :class="statusBadgeClass">{{ statusLabel }}</span>
        <span class="cb-badge cb-badge-neutral cb-hud">
          <Layers class="h-3 w-3" aria-hidden="true" />
          {{ t('home.questionsCountLabel', { count: quiz.questionCount }) }}
        </span>
      </div>

      <div>
        <RouterLink
          :to="`/quizzes/${quiz.id}`"
          class="text-base font-extrabold text-[var(--cb-px-text)] hover:text-[var(--cb-px-cyan)]"
        >
          {{ quiz.title }}
        </RouterLink>
        <p v-if="quiz.description" class="mt-1 line-clamp-2 text-xs leading-relaxed text-[var(--cb-px-muted)]">
          {{ quiz.description }}
        </p>
      </div>

      <div v-if="quiz.tags?.length" class="flex flex-wrap gap-1.5">
        <span
          v-for="tag in quiz.tags.slice(0, 4)"
          :key="tag"
          class="border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-deep)] px-1.5 py-0.5 text-[11px] font-semibold text-[var(--cb-px-muted)]"
        >
          #{{ tag }}
        </span>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <RouterLink
        v-if="canPlay"
        :to="`/play/${quiz.id}`"
        class="cb-btn cb-btn-primary text-xs"
      >
        <Play class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('home.playSoloBtn') }}</span>
      </RouterLink>

      <button
        v-if="canHost"
        type="button"
        class="cb-btn cb-btn-cyan text-xs"
        @click="emit('host', quiz)"
      >
        <Users class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('home.hostRoomBtn') }}</span>
      </button>

      <RouterLink
        v-if="canEdit"
        :to="`/quizzes/${quiz.id}/edit`"
        class="cb-btn cb-btn-secondary text-xs"
      >
        <FileEdit class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('home.editQuizBtn') }}</span>
      </RouterLink>

      <button
        v-if="canDuplicate"
        type="button"
        :disabled="cloning"
        class="cb-btn cb-btn-ghost text-xs"
        @click="emit('duplicate', quiz)"
      >
        <Copy class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('home.duplicateQuizBtn') }}</span>
      </button>
    </div>
  </article>
</template>
