<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { FileEdit, FileJson, Play, Plus, Search, Trash2, Users } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberConfirmModal from '@/shared/components/CyberConfirmModal.vue'
import CyberEmptyState from '@/shared/components/CyberEmptyState.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import HostRoomModal from '@/shared/components/room/HostRoomModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizPermissions } from '@/shared/composables/useQuizPermissions'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { QuizStatus, QuizSummary } from '@/shared/types/index'

const router = useRouter()
const quizStore = useQuizStore()
const { playSelect, playNav, playError } = useRetroSfx()
const { canHostRoom, canPlaySolo, isPlayableQuiz } = useQuizPermissions()

const statusFilter = ref<'all' | QuizStatus>('all')
const searchQuery = ref('')
const deleteTarget = ref<QuizSummary | null>(null)
const hostModalQuiz = ref<QuizSummary | null>(null)

const filteredQuizzes = computed(() => {
  const qText = searchQuery.value.trim().toLowerCase()
  return quizStore.quizzes.filter((q) => {
    if (statusFilter.value !== 'all' && q.status !== statusFilter.value) {
      return false
    }
    if (qText && !q.title.toLowerCase().includes(qText) && !q.description.toLowerCase().includes(qText)) {
      return false
    }
    return true
  })
})

async function loadLibrary(): Promise<void> {
  try {
    await quizStore.fetchQuizzes({ mine: true, limit: 50 })
  } catch {
    // Error handled inside quizStore.errorMessage
  }
}

async function confirmDelete(): Promise<void> {
  if (!deleteTarget.value) return
  try {
    await quizStore.deleteQuiz(deleteTarget.value.id)
    playNav()
    deleteTarget.value = null
  } catch {
    playError()
  }
}

async function handleRoomCreated(code: string): Promise<void> {
  hostModalQuiz.value = null
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

onMounted(() => {
  void loadLibrary()
})
</script>

<template>
  <div class="space-y-6">
    <section class="cb-dialog flex flex-wrap items-center justify-between gap-4 p-5">
      <div class="space-y-1">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="scroll" size="md" />
          <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-2xl">
            {{ t('library.title') }}
          </h1>
        </div>
        <p class="text-xs leading-relaxed text-[var(--cb-px-muted)]">{{ t('library.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap gap-2">
        <RouterLink to="/quizzes/new?import=1" class="cb-btn cb-btn-secondary min-h-10 text-xs" @click="playNav">
          <FileJson class="h-4 w-4 text-[var(--cb-px-cyan)]" aria-hidden="true" />
          <span>{{ t('builder.importExportBtn') }}</span>
        </RouterLink>
        <RouterLink :to="ROUTE_PATHS.QUIZ_NEW" class="cb-btn cb-btn-primary min-h-10 text-xs" @click="playNav">
          <Plus class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('nav.createQuiz') }}</span>
        </RouterLink>
      </div>
    </section>

    <section class="cb-panel flex flex-wrap items-center justify-between gap-3 p-4">
      <div role="tablist" class="flex flex-wrap gap-2">
        <button
          v-for="tab in [
            { id: 'all', label: t('library.tabAll') },
            { id: 'published', label: t('library.tabPublished') },
            { id: 'draft', label: t('library.tabDraft') },
            { id: 'archived', label: t('library.tabArchived') },
          ]"
          :key="tab.id"
          :data-testid="`library-tab-${tab.id}`"
          type="button"
          role="tab"
          :aria-selected="statusFilter === tab.id"
          class="cb-tab text-xs"
          :class="statusFilter === tab.id ? 'cb-tab-active' : ''"
          @click="playSelect(); statusFilter = tab.id as 'all' | QuizStatus"
        >
          {{ tab.label }}
        </button>
      </div>

      <div class="relative w-full sm:w-64">
        <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--cb-px-muted)]" aria-hidden="true" />
        <input
          v-model="searchQuery"
          type="search"
          :placeholder="t('explore.searchPlaceholder')"
          class="cb-input pl-9 text-xs"
        />
      </div>
    </section>

    <div v-if="quizStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
      {{ quizStore.errorMessage }}
    </div>

    <CyberSkeleton v-if="quizStore.loading" :rows="4" />

    <CyberEmptyState
      v-else-if="filteredQuizzes.length === 0"
      :title="t('library.emptyTitle')"
      :subtitle="t('library.emptyDesc')"
      icon="scroll"
    >
      <template #actions>
        <RouterLink :to="ROUTE_PATHS.QUIZ_NEW" class="cb-btn cb-btn-primary text-xs">
          {{ t('nav.createQuiz') }}
        </RouterLink>
      </template>
    </CyberEmptyState>

    <div v-else class="space-y-3">
      <article
        v-for="quiz in filteredQuizzes"
        :key="quiz.id"
        :data-testid="`library-row-${quiz.id}`"
        class="cb-card flex flex-wrap items-center justify-between gap-4 p-4"
      >
        <div class="min-w-0 flex-1 space-y-1.5">
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="cb-badge cb-badge-cyan">{{ quiz.categoryName || quiz.categorySlug }}</span>
            <span class="cb-badge" :class="quiz.status === 'published' ? 'cb-badge-emerald' : 'cb-badge-amber'">
              {{ t(`home.status.${quiz.status}`) }}
            </span>
            <span class="cb-badge cb-badge-neutral cb-hud">
              {{ t('home.questionsCountLabel', { count: quiz.questionCount }) }}
            </span>
          </div>
          <RouterLink
            :to="`/quizzes/${quiz.id}`"
            class="block truncate text-base font-extrabold text-[var(--cb-px-text)] hover:text-[var(--cb-px-cyan)]"
          >
            {{ quiz.title }}
          </RouterLink>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <RouterLink
            v-if="canPlaySolo && isPlayableQuiz(quiz)"
            :to="`/play/${quiz.id}`"
            class="cb-btn cb-btn-primary min-h-10 text-xs"
          >
            <Play class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('home.playSoloBtn') }}</span>
          </RouterLink>
          <button
            v-if="canHostRoom && isPlayableQuiz(quiz)"
            type="button"
            class="cb-btn cb-btn-cyan min-h-10 text-xs"
            @click="playSelect(); hostModalQuiz = quiz"
          >
            <Users class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('home.hostRoomBtn') }}</span>
          </button>
          <RouterLink :to="`/quizzes/${quiz.id}/edit`" class="cb-btn cb-btn-secondary min-h-10 text-xs">
            <FileEdit class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('home.editQuizBtn') }}</span>
          </RouterLink>
          <button
            type="button"
            :data-testid="`library-delete-${quiz.id}`"
            :disabled="quizStore.saving"
            class="cb-btn cb-btn-danger min-h-10 text-xs"
            @click="deleteTarget = quiz"
          >
            <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('builder.deleteQuizBtn') }}</span>
          </button>
        </div>
      </article>
    </div>

    <CyberConfirmModal
      :open="Boolean(deleteTarget)"
      :title="t('library.deleteTitle')"
      :message="deleteTarget ? t('library.deleteMessage', { title: deleteTarget.title }) : ''"
      :confirm-label="t('builder.deleteQuizBtn')"
      danger
      :busy="quizStore.saving"
      @update:open="(val) => { if (!val) deleteTarget = null }"
      @confirm="confirmDelete"
    />

    <HostRoomModal
      :open="Boolean(hostModalQuiz)"
      :quiz="hostModalQuiz"
      @close="hostModalQuiz = null"
      @created="handleRoomCreated"
    />
  </div>
</template>
