<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Eye, FileJson, Rocket, Save, Trash2 } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberConfirmModal from '@/shared/components/CyberConfirmModal.vue'
import QuestionListSidebar from './QuestionListSidebar.vue'
import QuestionEditorForm from './QuestionEditorForm.vue'
import TopicManagerPanel from './TopicManagerPanel.vue'
import QuizImportExportModal from './QuizImportExportModal.vue'
import QuizPreviewModal from './QuizPreviewModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem, EditorQuizDetail, QuestionInput, QuizVisibility, TopicInput } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const quizStore = useQuizStore()
const systemStore = useSystemStore()
const { playSuccess, playError, playNav } = useRetroSfx()

const activeQuizId = ref<string | null>(
  typeof route.params.id === 'string' && route.params.id ? route.params.id : null,
)
const selectedQuestionId = ref<string | null>(null)
const noticeMessage = ref<string | null>(null)
const showPreviewModal = ref(false)
const showImportExportModal = ref(false)
const showDeleteQuizConfirm = ref(false)

const metaForm = reactive({
  title: '',
  description: '',
  categorySlug: 'study',
  visibility: 'private' as QuizVisibility,
  tagsText: '',
  allowClone: true,
})

const editorQuiz = computed(() =>
  activeQuizId.value && quizStore.currentEditorQuiz?.id === activeQuizId.value ? quizStore.currentEditorQuiz : null,
)

const selectedQuestion = computed<EditorQuestionItem | null>(() => {
  if (!editorQuiz.value || !selectedQuestionId.value) return null
  return editorQuiz.value.questions.find((q) => q.id === selectedQuestionId.value) ?? null
})

function syncMetaFromEditor(): void {
  if (!editorQuiz.value) {
    metaForm.title = ''
    metaForm.description = ''
    metaForm.categorySlug = systemStore.categories[0]?.slug ?? 'study'
    metaForm.visibility = 'private'
    metaForm.tagsText = ''
    metaForm.allowClone = true
    selectedQuestionId.value = null
    return
  }
  metaForm.title = editorQuiz.value.title
  metaForm.description = editorQuiz.value.description
  metaForm.categorySlug = editorQuiz.value.categorySlug
  metaForm.visibility = editorQuiz.value.visibility
  metaForm.tagsText = editorQuiz.value.tags.join(', ')
  metaForm.allowClone = editorQuiz.value.allowClone
  if (!selectedQuestionId.value && editorQuiz.value.questions[0]) {
    selectedQuestionId.value = editorQuiz.value.questions[0].id
  }
}

async function loadExistingQuiz(id: string): Promise<void> {
  try {
    await quizStore.fetchQuizForEditor(id)
    syncMetaFromEditor()
  } catch {
    // Displayed by quizStore.errorMessage
  }
}

async function handleSaveMetadata(): Promise<void> {
  noticeMessage.value = null
  const tags = metaForm.tagsText
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  const payload = {
    categorySlug: metaForm.categorySlug,
    title: metaForm.title,
    description: metaForm.description,
    tags,
    visibility: metaForm.visibility,
    allowClone: metaForm.allowClone,
  }

  try {
    if (!activeQuizId.value) {
      const created = await quizStore.createQuiz(payload)
      activeQuizId.value = created.id
      syncMetaFromEditor()
      noticeMessage.value = t('builder.savedNotice')
      playSuccess()
      await router.replace(`/quizzes/${created.id}/edit`)
    } else {
      await quizStore.updateQuiz(activeQuizId.value, payload)
      syncMetaFromEditor()
      noticeMessage.value = t('builder.savedNotice')
      playSuccess()
    }
  } catch {
    playError()
  }
}

async function handleCreateTopic(input: TopicInput): Promise<void> {
  if (!activeQuizId.value) return
  try {
    await quizStore.createTopic(activeQuizId.value, input)
    playSuccess()
  } catch {
    playError()
  }
}

async function handleDeleteTopic(topicId: string): Promise<void> {
  if (!activeQuizId.value) return
  try {
    await quizStore.deleteTopic(activeQuizId.value, topicId)
    playNav()
  } catch {
    playError()
  }
}

async function handleSaveQuestion(payload: { questionId: string | null; input: QuestionInput }): Promise<void> {
  if (!activeQuizId.value) return
  noticeMessage.value = null
  try {
    if (payload.questionId) {
      const updated = await quizStore.updateQuestion(payload.questionId, payload.input)
      selectedQuestionId.value = updated.id
    } else {
      const created = await quizStore.createQuestion(activeQuizId.value, payload.input)
      selectedQuestionId.value = created.id
    }
    noticeMessage.value = t('builder.savedNotice')
    playSuccess()
  } catch {
    playError()
  }
}

async function handleDeleteQuestion(questionId: string): Promise<void> {
  try {
    await quizStore.deleteQuestion(questionId)
    playNav()
    if (selectedQuestionId.value === questionId) {
      selectedQuestionId.value = editorQuiz.value?.questions[0]?.id ?? null
    }
  } catch {
    playError()
  }
}

async function handleReorderQuestions(questionIds: string[]): Promise<void> {
  if (!activeQuizId.value) return
  try {
    await quizStore.reorderQuestions(activeQuizId.value, questionIds)
  } catch {
    playError()
  }
}

async function handlePublish(): Promise<void> {
  if (!activeQuizId.value) return
  noticeMessage.value = null
  try {
    await quizStore.publishQuiz(activeQuizId.value)
    noticeMessage.value = t('builder.publishedNotice')
    playSuccess()
  } catch {
    playError()
  }
}

async function confirmDeleteQuiz(): Promise<void> {
  if (!activeQuizId.value || !editorQuiz.value) return
  try {
    await quizStore.deleteQuiz(activeQuizId.value)
    showDeleteQuizConfirm.value = false
    playNav()
    await router.push('/')
  } catch {
    playError()
  }
}

async function handleImportedQuiz(imported: EditorQuizDetail): Promise<void> {
  activeQuizId.value = imported.id
  selectedQuestionId.value = imported.questions[0]?.id ?? null
  syncMetaFromEditor()
  noticeMessage.value = t('builder.savedNotice')
  playSuccess()
  await router.replace(`/quizzes/${imported.id}/edit`)
}

watch(
  () => route.params.id,
  (newId) => {
    const id = typeof newId === 'string' && newId ? newId : null
    activeQuizId.value = id
    if (id && quizStore.currentEditorQuiz?.id !== id) {
      void loadExistingQuiz(id)
    } else {
      syncMetaFromEditor()
    }
  },
)

onMounted(() => {
  if (activeQuizId.value) {
    void loadExistingQuiz(activeQuizId.value)
  } else {
    syncMetaFromEditor()
    if (route.query.import === '1') {
      showImportExportModal.value = true
    }
  }
})
</script>

<template>
  <div class="flex min-h-screen flex-1 flex-col lg:h-full lg:min-h-0 lg:overflow-hidden">
    <!-- Sticky Top Studio Toolbar (56px / compact controls) -->
    <header class="sticky top-0 z-20 flex min-h-14 shrink-0 flex-wrap items-center justify-between gap-3 border-b-2 border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-4 py-2 sm:px-6">
      <div class="flex min-w-0 items-center gap-3">
        <RouterLink to="/" class="cb-btn cb-btn-ghost min-h-10 px-3 text-xs" @click="playNav">
          <ArrowLeft class="h-4 w-4" aria-hidden="true" />
          <span class="hidden sm:inline">{{ t('builder.exitLabel') }}</span>
        </RouterLink>

        <div class="flex min-w-0 items-center gap-2">
          <PixelIcon name="scroll" size="sm" />
          <h1 class="truncate text-base font-extrabold text-[var(--cb-px-text)] sm:text-lg">
            {{ activeQuizId ? t('builder.editTitle') : t('builder.newTitle') }}
          </h1>
          <span
            v-if="editorQuiz"
            class="cb-badge"
            :class="editorQuiz.status === 'published' ? 'cb-badge-emerald' : 'cb-badge-amber'"
          >
            {{ t(`home.status.${editorQuiz.status}`) }}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-test="import-export-btn"
          class="cb-btn cb-btn-secondary min-h-10 text-xs"
          @click="showImportExportModal = true; playNav()"
        >
          <FileJson class="h-4 w-4 text-[var(--cb-px-cyan)]" aria-hidden="true" />
          <span>{{ t('builder.importExportBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="preview-quiz-btn"
          class="cb-btn cb-btn-secondary min-h-10 text-xs"
          @click="showPreviewModal = true; playNav()"
        >
          <Eye class="h-4 w-4 text-[var(--cb-px-cyan)]" aria-hidden="true" />
          <span>{{ t('builder.previewBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="publish-quiz-btn"
          :disabled="quizStore.saving"
          class="cb-btn cb-btn-primary min-h-10 text-xs"
          @click="handlePublish"
        >
          <Rocket class="h-4 w-4" aria-hidden="true" />
          <span>{{ quizStore.saving ? t('builder.publishingBtn') : t('builder.publishBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="delete-quiz-btn"
          :disabled="quizStore.saving"
          class="cb-btn cb-btn-danger min-h-10 text-xs"
          @click="showDeleteQuizConfirm = true"
        >
          <Trash2 class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('builder.deleteQuizBtn') }}</span>
        </button>
      </div>
    </header>

    <div class="mx-auto flex w-full max-w-[1440px] min-h-0 flex-1 flex-col gap-5 p-4 sm:p-6 lg:overflow-hidden">
      <div v-if="noticeMessage" role="status" class="cb-alert-success shrink-0 px-4 py-3 text-sm font-medium">
        {{ noticeMessage }}
      </div>
      <div v-if="quizStore.errorMessage" role="alert" class="cb-alert-error shrink-0 px-4 py-3 text-sm font-medium">
        {{ quizStore.errorMessage }}
      </div>

      <!-- 3-Pane Responsive Studio Layout -->
      <div
        data-testid="builder-studio-grid"
        class="grid min-h-0 flex-1 grid-cols-1 gap-5 lg:grid-cols-12 lg:overflow-hidden"
      >
        <!-- Left Rail: Topics & Ordered Question Navigator -->
        <div
          v-if="activeQuizId"
          data-testid="builder-left-rail"
          class="flex min-h-0 min-w-0 flex-col gap-4 lg:col-span-4 lg:h-full lg:overflow-hidden xl:col-span-3"
        >
          <TopicManagerPanel
            :topics="editorQuiz?.topics ?? []"
            :disabled="quizStore.saving"
            @create="handleCreateTopic"
            @delete="handleDeleteTopic"
          />

          <QuestionListSidebar
            :questions="editorQuiz?.questions ?? []"
            :selected-id="selectedQuestionId"
            :disabled="quizStore.saving"
            @select="selectedQuestionId = $event"
            @add="selectedQuestionId = null"
            @reorder="handleReorderQuestions"
          />
        </div>

        <!-- Center/Right Canvas: Question Form & Quiz Metadata -->
        <div
          data-testid="builder-main-canvas"
          class="min-h-0 min-w-0 space-y-5 lg:h-full lg:overflow-y-auto lg:pr-1"
          :class="activeQuizId ? 'lg:col-span-8 xl:col-span-9' : 'lg:col-span-12'"
        >
          <form
            data-test="metadata-form"
            class="cb-panel space-y-4 p-5"
            @submit.prevent="handleSaveMetadata"
          >
            <h2 class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
              {{ t('builder.metaSectionTitle') }}
            </h2>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <div class="min-w-0 sm:col-span-2">
                <label for="meta-title" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
                  {{ t('builder.titleLabel') }}
                </label>
                <input
                  id="meta-title"
                  v-model="metaForm.title"
                  data-test="quiz-title-input"
                  type="text"
                  required
                  :placeholder="t('builder.titlePlaceholder')"
                  class="cb-input"
                />
              </div>

              <div class="min-w-0">
                <label for="meta-cat" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
                  {{ t('builder.categoryLabel') }}
                </label>
                <select
                  id="meta-cat"
                  v-model="metaForm.categorySlug"
                  data-test="quiz-category-select"
                  class="cb-select"
                >
                  <option v-for="cat in systemStore.categories" :key="cat.slug" :value="cat.slug">
                    {{ cat.name }}
                  </option>
                </select>
              </div>

              <div class="min-w-0">
                <label for="meta-vis" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
                  {{ t('builder.visibilityLabel') }}
                </label>
                <select id="meta-vis" v-model="metaForm.visibility" class="cb-select">
                  <option value="public">{{ t('home.visibility.public') }}</option>
                  <option value="unlisted">{{ t('home.visibility.unlisted') }}</option>
                  <option value="private">{{ t('home.visibility.private') }}</option>
                </select>
              </div>
            </div>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div class="min-w-0">
                <label for="meta-desc" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
                  {{ t('builder.descLabel') }}
                </label>
                <input id="meta-desc" v-model="metaForm.description" type="text" class="cb-input" />
              </div>
              <div class="min-w-0">
                <label for="meta-tags" class="mb-1 block text-xs font-bold text-[var(--cb-px-muted)]">
                  {{ t('builder.tagsLabel') }}
                </label>
                <input
                  id="meta-tags"
                  v-model="metaForm.tagsText"
                  type="text"
                  :placeholder="t('builder.tagsPlaceholder')"
                  class="cb-input"
                />
              </div>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[var(--cb-px-border-steel)] pt-3">
              <label class="flex min-h-10 items-center gap-2 text-xs font-semibold text-[var(--cb-px-text)]">
                <input v-model="metaForm.allowClone" type="checkbox" class="h-4 w-4 accent-[var(--cb-px-cyan)]" />
                <span>{{ t('builder.allowCloneLabel') }}</span>
              </label>

              <button
                type="submit"
                data-test="save-metadata-btn"
                :disabled="quizStore.saving"
                class="cb-btn cb-btn-primary min-h-10 px-5 text-xs"
              >
                <Save class="h-4 w-4" aria-hidden="true" />
                <span>{{ quizStore.saving ? t('builder.savingMetadata') : t('builder.saveMetadataBtn') }}</span>
              </button>
            </div>
          </form>

          <QuestionEditorForm
            v-if="activeQuizId"
            :question="selectedQuestion"
            :topics="editorQuiz?.topics ?? []"
            :saving="quizStore.saving"
            @save="handleSaveQuestion"
            @delete="handleDeleteQuestion"
          />
        </div>
      </div>
    </div>

    <CyberConfirmModal
      :open="showDeleteQuizConfirm"
      :title="t('library.deleteTitle')"
      :message="t('builder.deleteQuizConfirm', { title: editorQuiz?.title || '' })"
      :confirm-label="t('builder.deleteQuizBtn')"
      danger
      :busy="quizStore.saving"
      @update:open="showDeleteQuizConfirm = $event"
      @confirm="confirmDeleteQuiz"
    />

    <QuizImportExportModal
      :open="showImportExportModal"
      :quiz-id="activeQuizId"
      :quiz-title="editorQuiz?.title"
      @close="showImportExportModal = false"
      @imported="handleImportedQuiz"
    />

    <QuizPreviewModal
      v-if="activeQuizId"
      :open="showPreviewModal"
      :quiz-id="activeQuizId"
      :questions="editorQuiz?.questions ?? []"
      @close="showPreviewModal = false"
    />
  </div>
</template>
