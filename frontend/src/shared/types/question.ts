/**
 * Canonical Phase 2 MVP question types evaluated symmetrically by Go and Vue handlers.
 */
export type QuestionType =
  | 'single_choice'
  | 'multiple_choice'
  | 'true_false'
  | 'short_answer'
  | 'fill_blank'
  | 'matching'

/**
 * Embedded media attachment metadata carried inside question stems or options.
 */
export interface MediaRef {
  mediaId?: string
  type: string
  url: string
  alt?: string
  caption?: string
}

/**
 * Uploaded media asset returned by POST /api/v1/media/upload.
 */
export interface MediaAsset {
  id: string
  uploaderId?: string
  contentType: string
  sizeBytes: number
  url: string
  createdAt: string
}

/**
 * Option entry shared across single-choice and multiple-choice questions.
 */
export interface ChoiceOption {
  id: string
  text: string
  media?: MediaRef
}

/**
 * Question content structure for single_choice and multiple_choice.
 */
export interface ChoiceQuestionContent {
  text: string
  media?: MediaRef[]
  options: ChoiceOption[]
}

/**
 * Question content structure for true_false.
 */
export interface TrueFalseContent {
  text: string
  media?: MediaRef[]
}

/**
 * Question content structure for short_answer.
 */
export interface ShortAnswerContent {
  text: string
  media?: MediaRef[]
  placeholder?: string
}

/**
 * Parsed segment token returned by backend BuildPublicPayload for fill_blank.
 */
export interface FillBlankSegment {
  type: 'text' | 'blank'
  value?: string
  blankId?: string
}

/**
 * Blank identifier metadata for fill_blank.
 */
export interface FillBlankMeta {
  id: string
}

/**
 * Question content structure for fill_blank templates containing {{blank_id}} tokens.
 */
export interface FillBlankContent {
  template: string
  text?: string
  media?: MediaRef[]
  segments?: FillBlankSegment[]
  blanks?: FillBlankMeta[]
}

/**
 * Single column entry in a matching question.
 */
export interface MatchingItem {
  id: string
  text: string
  media?: MediaRef
}

/**
 * Question content structure for left-right pair matching.
 */
export interface MatchingContent {
  text: string
  media?: MediaRef[]
  leftItems: MatchingItem[]
  rightItems: MatchingItem[]
}

/**
 * Union of all 6 MVP question content shapes.
 */
export type QuestionContent =
  | ChoiceQuestionContent
  | TrueFalseContent
  | ShortAnswerContent
  | FillBlankContent
  | MatchingContent

/**
 * Accepted answer configuration per blank in a fill_blank answer schema.
 */
export interface FillBlankAnswerEntry {
  acceptedAnswers: string[]
  caseSensitive: boolean
  trimWhitespace?: boolean
}

/**
 * Union of canonical type-specific answerSchema definitions edited in Quiz Builder.
 */
export type AnswerSchema =
  | { correctOptionId: string }
  | { correctOptionIds: string[] }
  | { correctValue: boolean }
  | {
      acceptedAnswers: string[]
      caseSensitive: boolean
      trimWhitespace?: boolean
      matchMode?: 'exact' | 'contains'
    }
  | { blanks: Record<string, FillBlankAnswerEntry> }
  | { pairs: Record<string, string> }

/**
 * Canonical per-question submission payload sent to preview-evaluate and game sessions.
 */
export type QuestionSubmission =
  | { selectedOptionId: string }
  | { selectedOptionIds: string[] }
  | { value: boolean }
  | { text: string }
  | { blanks: Record<string, string> }
  | { pairs: Record<string, string> }

/**
 * Difficulty, scoring, timer, and partial-credit settings attached to a question.
 */
export interface QuestionSettings {
  difficulty: string
  basePoints: number
  timeLimit: number
  partialCredit: boolean
}

/**
 * Deterministic evaluation outcome produced by QuestionEngine.
 */
export interface EvaluationResult {
  isCorrect: boolean
  correctnessRatio: number
  canonicalKey: string
  feedback?: Record<string, unknown>
}

