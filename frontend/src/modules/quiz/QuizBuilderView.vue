<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Eye, FileJson, Rocket, Save, Trash2 } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import QuestionListSidebar from './QuestionListSidebar.vue'
import QuestionEditorForm from './QuestionEditorForm.vue'
import TopicManagerPanel from './TopicManagerPanel.vue'
import QuizImportExportModal from './QuizImportExportModal.vue'
import QuizPreviewModal from './QuizPreviewModal.vue'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem, EditorQuizDetail, QuestionInput, QuizVisibility, TopicInput } from '@/shared/types/api'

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
  if (!editorQuiz.value || !selectedQuestionId.value) {
    return null
  }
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
    // Error handled in quizStore.errorMessage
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
    // Displayed by quizStore.errorMessage
  }
}

async function handleCreateTopic(input: TopicInput): Promise<void> {
  if (!activeQuizId.value) {
    return
  }
  try {
    await quizStore.createTopic(activeQuizId.value, input)
    playSuccess()
  } catch {
    playError()
    // Displayed by quizStore.errorMessage
  }
}

async function handleDeleteTopic(topicId: string): Promise<void> {
  if (!activeQuizId.value) {
    return
  }
  try {
    await quizStore.deleteTopic(activeQuizId.value, topicId)
    playNav()
  } catch {
    playError()
    // Displayed by quizStore.errorMessage
  }
}

async function handleSaveQuestion(payload: { questionId: string | null; input: QuestionInput }): Promise<void> {
  if (!activeQuizId.value) {
    return
  }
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
    // Displayed by quizStore.errorMessage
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
    // Displayed by quizStore.errorMessage
  }
}

async function handleReorderQuestions(questionIds: string[]): Promise<void> {
  if (!activeQuizId.value) {
    return
  }
  try {
    await quizStore.reorderQuestions(activeQuizId.value, questionIds)
  } catch {
    playError()
    // Displayed by quizStore.errorMessage
  }
}

async function handlePublish(): Promise<void> {
  if (!activeQuizId.value) {
    return
  }
  noticeMessage.value = null
  try {
    await quizStore.publishQuiz(activeQuizId.value)
    noticeMessage.value = t('builder.publishedNotice')
    playSuccess()
  } catch {
    playError()
    // Displayed cleanly via quizStore.errorMessage
  }
}

async function handleDeleteQuiz(): Promise<void> {
  if (!activeQuizId.value || !editorQuiz.value) {
    return
  }
  if (!window.confirm(t('builder.deleteQuizConfirm', { title: editorQuiz.value.title }))) {
    return
  }
  try {
    await quizStore.deleteQuiz(activeQuizId.value)
    playNav()
    await router.push('/')
  } catch {
    playError()
    // Displayed cleanly via quizStore.errorMessage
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
  <div class="mx-auto max-w-6xl space-y-6 px-4 py-8 sm:px-6">
    <div class="gba-panel flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:justify-between">
      <div class="space-y-2">
        <RouterLink to="/" class="gba-btn gba-btn-ghost gba-btn-compact px-3 py-1.5" @click="playNav">
          <ArrowLeft class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('builder.backHome') }}</span>
        </RouterLink>
        <div class="flex flex-wrap items-center gap-2.5">
          <PixelIcon name="scroll" size="md" />
          <h1 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B] sm:text-3xl">
            {{ activeQuizId ? t('builder.editTitle') : t('builder.newTitle') }}
          </h1>
          <span
            v-if="editorQuiz"
            class="gba-badge"
            :class="editorQuiz.status === 'published' ? 'gba-badge-emerald' : 'gba-badge-gold'"
          >
            {{ t(`home.status.${editorQuiz.status}`) }}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-test="import-export-btn"
          class="gba-btn gba-btn-secondary gba-btn-compact px-3.5 py-2"
          @click="showImportExportModal = true; playNav()"
        >
          <FileJson class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('builder.importExportBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="preview-quiz-btn"
          class="gba-btn gba-btn-secondary gba-btn-compact px-3.5 py-2"
          @click="showPreviewModal = true; playNav()"
        >
          <Eye class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('builder.previewBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="publish-quiz-btn"
          :disabled="quizStore.saving"
          class="gba-btn gba-btn-emerald px-4 py-2"
          @click="handlePublish"
        >
          <Rocket class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ quizStore.saving ? t('builder.publishingBtn') : t('builder.publishBtn') }}</span>
        </button>

        <button
          v-if="activeQuizId"
          type="button"
          data-test="delete-quiz-btn"
          :disabled="quizStore.saving"
          class="gba-btn gba-btn-danger gba-btn-compact px-3.5 py-2"
          @click="handleDeleteQuiz"
        >
          <Trash2 class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('builder.deleteQuizBtn') }}</span>
        </button>
      </div>
    </div>

    <div
      v-if="noticeMessage"
      role="status"
      class="gba-alert-success px-4 py-3 text-sm font-medium"
    >
      {{ noticeMessage }}
    </div>
    <div
      v-if="quizStore.errorMessage"
      role="alert"
      class="gba-alert-error px-4 py-3 text-sm font-medium"
    >
      {{ quizStore.errorMessage }}
    </div>

    <form
      data-test="metadata-form"
      class="gba-panel space-y-4 p-5"
      @submit.prevent="handleSaveMetadata"
    >
      <h2 class="font-pixel text-xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('builder.metaSectionTitle') }}</h2>

      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div class="sm:col-span-2">
          <label for="meta-title" class="mb-1 block text-xs font-semibold text-[#1E293B]">{{ t('builder.titleLabel') }}</label>
          <input
            id="meta-title"
            v-model="metaForm.title"
            data-test="quiz-title-input"
            type="text"
            required
            :placeholder="t('builder.titlePlaceholder')"
            class="gba-input"
          />
        </div>

        <div>
          <label for="meta-cat" class="mb-1 block text-xs font-semibold text-[#1E293B]">{{ t('builder.categoryLabel') }}</label>
          <select
            id="meta-cat"
            v-model="metaForm.categorySlug"
            data-test="quiz-category-select"
            class="gba-select"
          >
            <option v-for="cat in systemStore.categories" :key="cat.slug" :value="cat.slug">
              {{ cat.name }}
            </option>
          </select>
        </div>

        <div>
          <label for="meta-vis" class="mb-1 block text-xs font-semibold text-[#1E293B]">{{ t('builder.visibilityLabel') }}</label>
          <select id="meta-vis" v-model="metaForm.visibility" class="gba-select">
            <option value="public">{{ t('home.visibility.public') }}</option>
            <option value="unlisted">{{ t('home.visibility.unlisted') }}</option>
            <option value="private">{{ t('home.visibility.private') }}</option>
          </select>
        </div>
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label for="meta-desc" class="mb-1 block text-xs font-semibold text-[#1E293B]">{{ t('builder.descLabel') }}</label>
          <input id="meta-desc" v-model="metaForm.description" type="text" class="gba-input" />
        </div>
        <div>
          <label for="meta-tags" class="mb-1 block text-xs font-semibold text-[#1E293B]">{{ t('builder.tagsLabel') }}</label>
          <input
            id="meta-tags"
            v-model="metaForm.tagsText"
            type="text"
            :placeholder="t('builder.tagsPlaceholder')"
            class="gba-input"
          />
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-3">
        <label class="flex min-h-11 items-center gap-2 text-xs font-semibold text-[#1E293B]">
          <input v-model="metaForm.allowClone" type="checkbox" class="h-5 w-5 accent-[#2563EB]" />
          <span>{{ t('builder.allowCloneLabel') }}</span>
        </label>

        <button
          type="submit"
          data-test="save-metadata-btn"
          :disabled="quizStore.saving"
          class="gba-btn gba-btn-primary px-5 py-2"
        >
          <Save class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ quizStore.saving ? t('builder.savingMetadata') : t('builder.saveMetadataBtn') }}</span>
        </button>
      </div>
    </form>

    <template v-if="activeQuizId">
      <TopicManagerPanel
        :topics="editorQuiz?.topics ?? []"
        :disabled="quizStore.saving"
        @create="handleCreateTopic"
        @delete="handleDeleteTopic"
      />

      <div class="grid gap-6 lg:grid-cols-12">
        <div class="lg:col-span-4">
          <QuestionListSidebar
            :questions="editorQuiz?.questions ?? []"
            :selected-id="selectedQuestionId"
            :disabled="quizStore.saving"
            @select="selectedQuestionId = $event"
            @add="selectedQuestionId = null"
            @reorder="handleReorderQuestions"
          />
        </div>

        <div class="lg:col-span-8">
          <QuestionEditorForm
            :question="selectedQuestion"
            :topics="editorQuiz?.topics ?? []"
            :saving="quizStore.saving"
            @save="handleSaveQuestion"
            @delete="handleDeleteQuestion"
          />
        </div>
      </div>
    </template>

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
