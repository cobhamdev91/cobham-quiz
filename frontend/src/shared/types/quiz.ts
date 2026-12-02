import type {
  AnswerSchema,
  EvaluationResult,
  QuestionContent,
  QuestionSettings,
  QuestionType,
} from './question'

/**
 * Visibility states governing quiz catalog visibility and cloning access.
 */
export type QuizVisibility = 'public' | 'unlisted' | 'private'

/**
 * Lifecycle publication statuses for a quiz.
 */
export type QuizStatus = 'draft' | 'published' | 'archived'

/**
 * Quiz summary metadata rendered in catalog cards and editor headers.
 */
export interface QuizSummary {
  id: string
  ownerId?: string
  ownerUsername?: string
  categoryId: string
  categorySlug: string
  categoryName: string
  slug: string
  title: string
  description: string
  tags: string[]
  visibility: QuizVisibility
  allowClone: boolean
  defaultRules: Record<string, unknown>
  status: QuizStatus
  topicCount: number
  questionCount: number
  createdAt: string
  updatedAt: string
}

/**
 * Ordered topic section inside a quiz.
 */
export interface TopicItem {
  id: string
  quizId: string
  orderIndex: number
  title: string
  description: string
  createdAt: string
}

/**
 * Sanitized learner-facing question payload with zero answer leakage.
 */
export interface PublicQuestionItem {
  id: string
  quizId: string
  topicId?: string
  type: QuestionType
  content: QuestionContent
  settings: QuestionSettings
  orderIndex: number
}

/**
 * Full editable question item exposed only to quiz owners and administrators.
 */
export interface EditorQuestionItem extends PublicQuestionItem {
  answerSchema: AnswerSchema
  explanation: string
  createdAt: string
  updatedAt: string
}

/**
 * Complete sanitized quiz response returned by GET /api/v1/quizzes/{id}.
 */
export interface PublicQuizDetail extends QuizSummary {
  topics: TopicItem[]
  questions: PublicQuestionItem[]
}

/**
 * Complete editable quiz response returned by GET /api/v1/quizzes/{id}?view=editor.
 */
export interface EditorQuizDetail extends QuizSummary {
  topics: TopicItem[]
  questions: EditorQuestionItem[]
}

/**
 * Canonical versioned JSON export/import envelope for portable quizzes.
 */
export interface PortableQuizPayload {
  schemaVersion: number
  title: string
  description?: string
  categorySlug: string
  tags?: string[]
  visibility?: QuizVisibility
  allowClone?: boolean
  defaultRules?: Record<string, unknown>
  topics?: Array<{ title: string; description?: string }>
  questions: Array<{
    topicIndex?: number
    topicTitle?: string
    type: QuestionType
    content: QuestionContent
    answerSchema: AnswerSchema
    settings: QuestionSettings
    explanation?: string
  }>
}

/**
 * Preview dry-run grading response from POST /api/v1/quizzes/{id}/preview-evaluate.
 */
export interface PreviewEvaluationResult {
  questionId: string
  evaluation: EvaluationResult
  explanation: string
  answerSchema: AnswerSchema
}

/**
 * Filter parameters accepted by GET /api/v1/quizzes.
 */
export interface QuizzesQueryFilter {
  category?: string
  tag?: string
  search?: string
  ownerId?: string
  mine?: boolean
  visibility?: QuizVisibility
  status?: QuizStatus
  limit?: number
  offset?: number
}

/**
 * Paginated quiz listing payload from GET /api/v1/quizzes.
 */
export interface QuizzesListResponse {
  quizzes: QuizSummary[]
  total: number
  limit: number
  offset: number
}

/**
 * Input payload for creating or updating quiz metadata.
 */
export interface QuizMetadataInput {
  categoryId?: string
  categorySlug?: string
  title: string
  description: string
  tags: string[]
  visibility: QuizVisibility
  allowClone: boolean
  defaultRules?: Record<string, unknown>
}

/**
 * Input payload for creating or updating a quiz topic.
 */
export interface TopicInput {
  title: string
  description: string
}

/**
 * Input payload for creating or updating a question definition.
 */
export interface QuestionInput {
  topicId?: string
  type: QuestionType
  content: QuestionContent
  answerSchema: AnswerSchema
  settings: QuestionSettings
  explanation: string
}

