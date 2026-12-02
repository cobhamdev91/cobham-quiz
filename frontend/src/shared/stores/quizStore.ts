import { ref } from 'vue'
import { defineStore } from 'pinia'
import { apiClient } from '@/shared/api/client'
import { runAsync } from '@/shared/stores/storeHelpers'
import type {
  EditorQuestionItem,
  EditorQuizDetail,
  MediaAsset,
  PortableQuizPayload,
  PreviewEvaluationResult,
  PublicQuizDetail,
  QuestionInput,
  QuestionSubmission,
  QuizMetadataInput,
  QuizSummary,
  QuizzesListResponse,
  QuizzesQueryFilter,
  TopicInput,
  TopicItem,
} from '@/shared/types/index'

function buildQuizQueryString(filter: QuizzesQueryFilter): string {
  const params = new URLSearchParams()
  if (filter.category) params.set('category', filter.category)
  if (filter.tag) params.set('tag', filter.tag)
  if (filter.search) params.set('search', filter.search)
  if (filter.ownerId) params.set('ownerId', filter.ownerId)
  if (filter.mine) params.set('mine', 'true')
  if (filter.visibility) params.set('visibility', filter.visibility)
  if (filter.status) params.set('status', filter.status)
  if (filter.limit !== undefined) params.set('limit', String(filter.limit))
  if (filter.offset !== undefined) params.set('offset', String(filter.offset))
  const qs = params.toString()
  return qs ? `?${qs}` : ''
}

/**
 * Pinia store managing quiz catalog discovery, Quiz Builder CRUD, reordering, JSON import/export, preview grading, and media uploads.
 */
export const useQuizStore = defineStore('quiz', () => {
  const quizzes = ref<QuizSummary[]>([])
  const total = ref(0)
  const currentPublicQuiz = ref<PublicQuizDetail | null>(null)
  const currentEditorQuiz = ref<EditorQuizDetail | null>(null)
  const loading = ref(false)
  const saving = ref(false)
  const errorMessage = ref<string | null>(null)

  /**
   * Clears the active error banner message.
   */
  function clearError(): void {
    errorMessage.value = null
  }

  /**
   * Fetches filtered quiz summaries from GET /api/v1/quizzes.
   */
  async function fetchQuizzes(filter: QuizzesQueryFilter = {}): Promise<QuizzesListResponse> {
    return runAsync({ loading, errorMessage }, async () => {
      const qs = buildQuizQueryString(filter)
      const res = await apiClient.get<QuizzesListResponse>(`/quizzes${qs}`)
      quizzes.value = res.quizzes
      total.value = res.total
      return res
    })
  }

  /**
   * Loads the sanitized public detail for a quiz from GET /api/v1/quizzes/{id}.
   */
  async function fetchQuizPublic(id: string): Promise<PublicQuizDetail> {
    return runAsync({ loading, errorMessage }, async () => {
      const res = await apiClient.get<{ quiz: PublicQuizDetail }>(`/quizzes/${id}`)
      currentPublicQuiz.value = res.quiz
      return res.quiz
    })
  }

  /**
   * Loads full editable quiz details including answer schemas for the owner or admin.
   */
  async function fetchQuizForEditor(id: string): Promise<EditorQuizDetail> {
    return runAsync({ loading, errorMessage }, async () => {
      const res = await apiClient.get<{ quiz: EditorQuizDetail }>(`/quizzes/${id}?view=editor`)
      currentEditorQuiz.value = res.quiz
      return res.quiz
    })
  }

  /**
   * Creates a new draft quiz and initializes currentEditorQuiz state.
   */
  async function createQuiz(input: QuizMetadataInput): Promise<QuizSummary> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ quiz: QuizSummary }>('/quizzes', input)
      currentEditorQuiz.value = { ...res.quiz, topics: [], questions: [] }
      return res.quiz
    })
  }

  /**
   * Updates editable quiz metadata and synchronizes currentEditorQuiz header fields.
   */
  async function updateQuiz(id: string, input: QuizMetadataInput): Promise<QuizSummary> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.patch<{ quiz: QuizSummary }>(`/quizzes/${id}`, input)
      if (currentEditorQuiz.value?.id === id) {
        currentEditorQuiz.value = { ...currentEditorQuiz.value, ...res.quiz }
      }
      return res.quiz
    })
  }

  /**
   * Deletes a quiz permanently and removes it from cached catalog lists.
   */
  async function deleteQuiz(id: string): Promise<void> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      await apiClient.delete(`/quizzes/${id}`)
      quizzes.value = quizzes.value.filter((q) => q.id !== id)
      if (currentEditorQuiz.value?.id === id) {
        currentEditorQuiz.value = null
      }
    })
  }

  /**
   * Validates and publishes a quiz via POST /api/v1/quizzes/{id}/publish.
   */
  async function publishQuiz(id: string): Promise<QuizSummary> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ quiz: QuizSummary }>(`/quizzes/${id}/publish`)
      if (currentEditorQuiz.value?.id === id) {
        currentEditorQuiz.value = { ...currentEditorQuiz.value, ...res.quiz }
      }
      return res.quiz
    })
  }

  /**
   * Clones an existing quiz into the caller's draft workspace.
   */
  async function duplicateQuiz(id: string): Promise<QuizSummary> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ quiz: QuizSummary }>(`/quizzes/${id}/duplicate`)
      return res.quiz
    })
  }

  /**
   * Creates a new topic section inside quizId.
   */
  async function createTopic(quizId: string, input: TopicInput): Promise<TopicItem> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ topic: TopicItem }>(`/quizzes/${quizId}/topics`, input)
      if (currentEditorQuiz.value?.id === quizId) {
        currentEditorQuiz.value.topics.push(res.topic)
        currentEditorQuiz.value.topicCount = currentEditorQuiz.value.topics.length
      }
      return res.topic
    })
  }

  /**
   * Updates an existing topic within quizId.
   */
  async function updateTopic(quizId: string, topicId: string, input: TopicInput): Promise<TopicItem> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.patch<{ topic: TopicItem }>(`/quizzes/${quizId}/topics/${topicId}`, input)
      if (currentEditorQuiz.value?.id === quizId) {
        currentEditorQuiz.value.topics = currentEditorQuiz.value.topics.map((tp) =>
          tp.id === topicId ? res.topic : tp,
        )
      }
      return res.topic
    })
  }

  /**
   * Removes a topic section from quizId and detaches linked questions cleanly in local state.
   */
  async function deleteTopic(quizId: string, topicId: string): Promise<void> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      await apiClient.delete(`/quizzes/${quizId}/topics/${topicId}`)
      if (currentEditorQuiz.value?.id === quizId) {
        currentEditorQuiz.value.topics = currentEditorQuiz.value.topics.filter((tp) => tp.id !== topicId)
        currentEditorQuiz.value.topicCount = currentEditorQuiz.value.topics.length
        currentEditorQuiz.value.questions = currentEditorQuiz.value.questions.map((q) =>
          q.topicId === topicId ? { ...q, topicId: undefined } : q,
        )
      }
    })
  }

  /**
   * Validates and creates a new question on quizId.
   */
  async function createQuestion(quizId: string, input: QuestionInput): Promise<EditorQuestionItem> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ question: EditorQuestionItem }>(`/quizzes/${quizId}/questions`, input)
      if (currentEditorQuiz.value?.id === quizId) {
        currentEditorQuiz.value.questions.push(res.question)
        currentEditorQuiz.value.questionCount = currentEditorQuiz.value.questions.length
      }
      return res.question
    })
  }

  /**
   * Saves updates to an existing question via PATCH /api/v1/questions/{id}.
   */
  async function updateQuestion(questionId: string, input: QuestionInput): Promise<EditorQuestionItem> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.patch<{ question: EditorQuestionItem }>(`/questions/${questionId}`, input)
      if (currentEditorQuiz.value) {
        currentEditorQuiz.value.questions = currentEditorQuiz.value.questions.map((q) =>
          q.id === questionId ? res.question : q,
        )
      }
      return res.question
    })
  }

  /**
   * Soft-deletes a question and reflects possible draft demotion if questionCount drops to zero.
   */
  async function deleteQuestion(questionId: string): Promise<void> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      await apiClient.delete(`/questions/${questionId}`)
      if (currentEditorQuiz.value) {
        currentEditorQuiz.value.questions = currentEditorQuiz.value.questions.filter((q) => q.id !== questionId)
        currentEditorQuiz.value.questionCount = currentEditorQuiz.value.questions.length
        if (currentEditorQuiz.value.questionCount === 0 && currentEditorQuiz.value.status === 'published') {
          currentEditorQuiz.value.status = 'draft'
        }
      }
    })
  }

  /**
   * Persists drag-and-drop question ordering via PUT /api/v1/quizzes/{id}/questions/reorder.
   */
  async function reorderQuestions(quizId: string, questionIds: string[]): Promise<EditorQuestionItem[]> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.put<{ questions: EditorQuestionItem[] }>(`/quizzes/${quizId}/questions/reorder`, {
        questionIds,
      })
      if (currentEditorQuiz.value?.id === quizId) {
        currentEditorQuiz.value.questions = res.questions
      }
      return res.questions
    })
  }

  /**
   * Evaluates one question submission in Quiz Builder preview mode.
   */
  async function evaluatePreview(
    quizId: string,
    questionId: string,
    submission: QuestionSubmission,
  ): Promise<PreviewEvaluationResult> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      return await apiClient.post<PreviewEvaluationResult>(`/quizzes/${quizId}/preview-evaluate`, {
        questionId,
        submission,
      })
    })
  }

  /**
   * Atomically validates and imports a Cobham v1 or legacy JSON quiz payload.
   */
  async function importQuiz(payload: unknown): Promise<EditorQuizDetail> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const res = await apiClient.post<{ quiz: EditorQuizDetail }>('/quizzes/import', payload)
      currentEditorQuiz.value = res.quiz
      return res.quiz
    })
  }

  /**
   * Exports full portable JSON definition for an owned or admin-moderated quiz.
   */
  async function exportQuiz(quizId: string): Promise<PortableQuizPayload> {
    return runAsync({ loading, errorMessage }, async () => {
      return await apiClient.get<PortableQuizPayload>(`/quizzes/${quizId}/export`)
    })
  }

  /**
   * Uploads a binary image/audio/video file via multipart FormData to /api/v1/media/upload.
   */
  async function uploadMedia(file: File): Promise<MediaAsset> {
    return runAsync({ loading: saving, errorMessage }, async () => {
      const formData = new FormData()
      formData.append('file', file)
      const res = await apiClient.postFormData<{ asset: MediaAsset }>('/media/upload', formData)
      return res.asset
    })
  }

  return {
    quizzes,
    total,
    currentPublicQuiz,
    currentEditorQuiz,
    loading,
    saving,
    errorMessage,
    clearError,
    fetchQuizzes,
    fetchQuizPublic,
    fetchQuizForEditor,
    createQuiz,
    updateQuiz,
    deleteQuiz,
    publishQuiz,
    duplicateQuiz,
    createTopic,
    updateTopic,
    deleteTopic,
    createQuestion,
    updateQuestion,
    deleteQuestion,
    reorderQuestions,
    evaluatePreview,
    importQuiz,
    exportQuiz,
    uploadMedia,
  }
})
