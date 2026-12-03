<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Alert, Badge, Button, EmptyState, PixelIcon, Skeleton } from '@cobham/ui-vue'
import { ArrowLeft, Copy, FileEdit, Layers, Play, Users } from 'lucide-vue-next'
import HostRoomModal from '@/shared/components/room/HostRoomModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizPermissions } from '@/shared/composables/useQuizPermissions'
import { useAuthStore } from '@/shared/stores/authStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const quizStore = useQuizStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const {
  canCreateQuiz,
  canHostRoom,
  canPlaySolo,
  soloDisabledNotice,
  canEditQuiz,
  canDuplicateQuiz,
  isPlayableQuiz,
} = useQuizPermissions()

const quizId = computed(() => String(route.params.id ?? ''))
const quiz = computed(() => (quizStore.currentPublicQuiz?.id === quizId.value ? quizStore.currentPublicQuiz : null))
const isRoomLockedGuest = computed(() => Boolean(authStore.isGuest && authStore.user?.roomCode))
const cloning = ref(false)
const hostModalOpen = ref(false)

function questionStemPreview(q: PublicQuestionItem): string {
  const c = q.content as { text?: string; template?: string }
  return c.text || c.template || t(`question.type.${q.type}`)
}

async function handleDuplicate(): Promise<void> {
  if (!quiz.value || cloning.value) return
  cloning.value = true
  try {
    const cloned = await quizStore.duplicateQuiz(quiz.value.id)
    playSuccess()
    await router.push(`/quizzes/${cloned.id}/edit`)
  } catch {
    playError()
  } finally {
    cloning.value = false
  }
}

async function handleRoomCreated(code: string): Promise<void> {
  hostModalOpen.value = false
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

onMounted(() => {
  if (quizId.value) {
    void quizStore.fetchQuizPublic(quizId.value).catch(() => undefined)
  }
})
</script>

<template>
  <div class="space-y-6">
    <div>
      <RouterLink to="/explore" class="cb-btn cb-btn-ghost text-xs" @click="playNav">
        <ArrowLeft class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('quizDetail.backExplore') }}</span>
      </RouterLink>
    </div>

    <div v-if="quizStore.loading && !quiz" class="cb-panel space-y-3 p-4" aria-hidden="true">
      <Skeleton width="35%" height="1rem" />
      <Skeleton width="90%" height="0.75rem" />
      <Skeleton width="82%" height="0.75rem" />
      <Skeleton width="74%" height="0.75rem" />
      <Skeleton width="60%" height="0.75rem" />
    </div>

    <Alert v-else-if="quizStore.errorMessage && !quiz" tone="danger" class="text-sm font-medium">
      {{ quizStore.errorMessage }}
    </Alert>

    <template v-else-if="quiz">
      <section class="cb-dialog space-y-5 p-6">
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="info">{{ quiz.categoryName || quiz.categorySlug }}</Badge>
          <Badge :variant="quiz.status === 'published' ? 'primary' : 'warn'">
            {{ t(`home.status.${quiz.status}`) }}
          </Badge>
          <Badge variant="neutral">
            {{ t(`home.visibility.${quiz.visibility}`) }}
          </Badge>
          <Badge variant="neutral" class="cb-mono">
            <Layers class="h-3 w-3" aria-hidden="true" />
            {{ t('quizDetail.questionsCount', { count: quiz.questionCount }) }}
          </Badge>
          <Badge variant="neutral" class="cb-mono">
            {{ t('quizDetail.topicsCount', { count: quiz.topicCount }) }}
          </Badge>
        </div>

        <div class="space-y-2">
          <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-3xl">
            {{ quiz.title }}
          </h1>
          <p class="text-sm leading-relaxed text-[var(--cb-muted)]">
            {{ quiz.description || t('home.emptyDescription') }}
          </p>
          <p v-if="quiz.ownerUsername" class="cb-mono text-xs text-[var(--cb-dim)]">
            {{ t('quizDetail.authorLabel', { name: quiz.ownerUsername }) }}
          </p>
        </div>

        <Alert v-if="isRoomLockedGuest" tone="warn" class="text-xs font-semibold">
          {{ t('quizDetail.guestSoloBlocked') }}
        </Alert>
        <Alert v-else-if="!canPlaySolo" tone="warn" class="text-xs font-semibold">
          {{ soloDisabledNotice }}
        </Alert>

        <div class="flex flex-wrap items-center gap-2.5 border-t-2 border-[var(--cb-border-steel)] pt-4">
          <RouterLink
            v-if="canPlaySolo && isPlayableQuiz(quiz)"
            :to="`/play/${quiz.id}`"
            class="cb-btn cb-btn-primary min-h-11"
            @click="playNav"
          >
            <Play class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.playSoloCta') }}</span>
          </RouterLink>

          <Button
            v-if="canHostRoom && isPlayableQuiz(quiz)"
            variant="info"
            class="min-h-11"
            @click="playSelect(); hostModalOpen = true"
          >
            <Users class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.createRoomCta') }}</span>
          </Button>

          <Button
            v-if="canDuplicateQuiz(quiz)"
            variant="secondary"
            :disabled="cloning"
            class="min-h-11"
            @click="handleDuplicate"
          >
            <Copy class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.duplicateCta') }}</span>
          </Button>

          <RouterLink
            v-if="canCreateQuiz && canEditQuiz(quiz)"
            :to="`/quizzes/${quiz.id}/edit`"
            class="cb-btn cb-btn-warn min-h-11"
            @click="playNav"
          >
            <FileEdit class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.editCta') }}</span>
          </RouterLink>
        </div>
      </section>

      <section class="cb-panel space-y-4 p-5">
        <div class="flex items-center gap-2">
          <PixelIcon name="scroll" :size="16" />
          <h2 class="text-base font-extrabold text-[var(--cb-text)]">
            {{ t('quizDetail.previewHeading') }}
          </h2>
        </div>

        <EmptyState
          v-if="!quiz.questions || quiz.questions.length === 0"
          :title="t('quizDetail.noQuestions')"
          description=""
          icon="book"
        />

        <ol v-else class="cb-scroll max-h-[520px] space-y-2.5 overflow-y-auto pr-1">
          <li
            v-for="(q, idx) in quiz.questions"
            :key="q.id"
            class="cb-panel-recessed flex flex-wrap items-start justify-between gap-2 p-3"
          >
            <div class="min-w-0 flex-1 space-y-1">
              <Badge variant="neutral">#{{ idx + 1 }} · {{ t(`question.type.${q.type}`) }}</Badge>
              <p class="text-sm font-semibold text-[var(--cb-text)]">{{ questionStemPreview(q) }}</p>
            </div>
            <span class="cb-mono text-xs text-[var(--cb-warn-fg)]">
              {{ t('room.arena.pointsDelta', { delta: q.settings.basePoints }) }}
            </span>
          </li>
        </ol>
      </section>

      <HostRoomModal
        :open="hostModalOpen"
        :quiz="quiz"
        @close="hostModalOpen = false"
        @created="handleRoomCreated"
      />
    </template>
  </div>
</template>
