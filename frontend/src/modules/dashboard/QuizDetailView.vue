<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Copy, FileEdit, Layers, Lock, Play, Users } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberEmptyState from '@/shared/components/CyberEmptyState.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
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

    <CyberSkeleton v-if="quizStore.loading && !quiz" :rows="5" />

    <div v-else-if="quizStore.errorMessage && !quiz" role="alert" class="cb-alert-error p-4 text-sm font-medium">
      {{ quizStore.errorMessage }}
    </div>

    <template v-else-if="quiz">
      <section class="cb-dialog space-y-5 p-6">
        <div class="flex flex-wrap items-center gap-2">
          <span class="cb-badge cb-badge-cyan">{{ quiz.categoryName || quiz.categorySlug }}</span>
          <span class="cb-badge" :class="quiz.status === 'published' ? 'cb-badge-emerald' : 'cb-badge-amber'">
            {{ t(`home.status.${quiz.status}`) }}
          </span>
          <span class="cb-badge cb-badge-neutral">
            {{ t(`home.visibility.${quiz.visibility}`) }}
          </span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            <Layers class="h-3 w-3" aria-hidden="true" />
            {{ t('quizDetail.questionsCount', { count: quiz.questionCount }) }}
          </span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            {{ t('quizDetail.topicsCount', { count: quiz.topicCount }) }}
          </span>
        </div>

        <div class="space-y-2">
          <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
            {{ quiz.title }}
          </h1>
          <p class="text-sm leading-relaxed text-[var(--cb-px-muted)]">
            {{ quiz.description || t('home.emptyDescription') }}
          </p>
          <p v-if="quiz.ownerUsername" class="cb-hud text-xs text-[var(--cb-px-dim)]">
            {{ t('quizDetail.authorLabel', { name: quiz.ownerUsername }) }}
          </p>
        </div>

        <div v-if="isRoomLockedGuest" role="status" class="cb-alert-warn flex items-center gap-2 p-3 text-xs font-semibold">
          <Lock class="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{{ t('quizDetail.guestSoloBlocked') }}</span>
        </div>
        <div v-else-if="!canPlaySolo" class="cb-alert-warn flex items-center gap-2 p-3 text-xs font-semibold">
          <Lock class="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{{ soloDisabledNotice }}</span>
        </div>

        <div class="flex flex-wrap items-center gap-2.5 border-t-2 border-[var(--cb-px-border-steel)] pt-4">
          <RouterLink
            v-if="canPlaySolo && isPlayableQuiz(quiz)"
            :to="`/play/${quiz.id}`"
            class="cb-btn cb-btn-primary min-h-11"
            @click="playNav"
          >
            <Play class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.playSoloCta') }}</span>
          </RouterLink>

          <button
            v-if="canHostRoom && isPlayableQuiz(quiz)"
            type="button"
            class="cb-btn cb-btn-cyan min-h-11"
            @click="playSelect(); hostModalOpen = true"
          >
            <Users class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.createRoomCta') }}</span>
          </button>

          <button
            v-if="canDuplicateQuiz(quiz)"
            type="button"
            :disabled="cloning"
            class="cb-btn cb-btn-secondary min-h-11"
            @click="handleDuplicate"
          >
            <Copy class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.duplicateCta') }}</span>
          </button>

          <RouterLink
            v-if="canCreateQuiz && canEditQuiz(quiz)"
            :to="`/quizzes/${quiz.id}/edit`"
            class="cb-btn cb-btn-amber min-h-11"
            @click="playNav"
          >
            <FileEdit class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('quizDetail.editCta') }}</span>
          </RouterLink>
        </div>
      </section>

      <section class="cb-panel space-y-4 p-5">
        <div class="flex items-center gap-2">
          <PixelIcon name="scroll" size="sm" />
          <h2 class="text-base font-extrabold text-[var(--cb-px-text)]">
            {{ t('quizDetail.previewHeading') }}
          </h2>
        </div>

        <CyberEmptyState
          v-if="!quiz.questions || quiz.questions.length === 0"
          :title="t('quizDetail.noQuestions')"
          icon="book"
        />

        <ol v-else class="max-h-[520px] space-y-2.5 overflow-y-auto pr-1">
          <li
            v-for="(q, idx) in quiz.questions"
            :key="q.id"
            class="cb-panel-muted flex flex-wrap items-start justify-between gap-2 p-3"
          >
            <div class="min-w-0 flex-1 space-y-1">
              <span class="cb-badge cb-badge-neutral">#{{ idx + 1 }} · {{ t(`question.type.${q.type}`) }}</span>
              <p class="text-sm font-semibold text-[var(--cb-px-text)]">{{ questionStemPreview(q) }}</p>
            </div>
            <span class="cb-hud text-xs text-[var(--cb-px-amber)]">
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
