import type {
  AnswerSchema,
  EvaluationResult,
  QuestionContent,
  QuestionSettings,
  QuestionSubmission,
  QuestionType,
} from './question'

/**
 * Built-in Solo game mode identifiers supported by the backend ModeRegistry.
 */
export type GameModeId = 'classic' | 'practice' | 'time_attack' | 'survival' | string

/**
 * Navigation strategies supported by SessionRules.
 */
export type NavigationMode = 'sequential_locked' | 'free_sheet'

/**
 * Feedback reveal timings supported by SessionRules.
 */
export type RevealTiming = 'immediate' | 'on_question_end' | 'on_game_end'

/**
 * Game session lifecycle statuses synchronized between server and client.
 */
export type SessionStatus = 'in_progress' | 'paused' | 'completed' | 'cancelled'

/**
 * Practice remediation filter options backed by user_question_progress.
 */
export type ReviewFilter = 'all' | 'wrong' | 'flagged' | 'wrong_or_flagged'

/**
 * Score breakdown component identifiers emitted by ScoringPipeline.
 */
export type ScoringComponent = 'base' | 'difficulty' | 'speed' | 'streak' | 'penalty' | string

/**
 * Validated game session configuration and rule toggles.
 */
export interface SessionRules {
  questionLimit: number
  topicIds?: string[]
  reviewFilter: ReviewFilter
  navigationMode?: NavigationMode
  allowAnswerChange?: boolean
  revealTiming?: RevealTiming
  maxLives?: number
  stopOnLastSurvivor?: boolean
  shuffleQuestions: boolean
  shuffleOptions: boolean
  questionTimeLimitSec: number
  globalTimeLimitSec: number
  speedBonusEnabled: boolean
  speedBonusMax: number
  streakBonusEnabled: boolean
  streakStepBonus: number
  streakMaxCap: number
  difficultyMultiplier: boolean
  negativePenalty: number
  minScore: number
  immediateFeedback: boolean
  allowPause: boolean
  allowSkip: boolean
}

/**
 * Feature capabilities advertised for a registered game mode.
 */
export interface ModeCapabilities {
  usesPerQuestionTimer: boolean
  usesGlobalTimer: boolean
  supportsTopicFilter: boolean
  supportsReviewFilter: boolean
  supportsPause: boolean
  supportsSkip: boolean
  supportsImmediateReview: boolean
  supportsScoring: boolean
  supportsSurvival: boolean
  supportsFreeSheet: boolean
}

/**
 * Discoverable game mode descriptor returned by GET /api/v1/game-modes.
 */
export interface GameModeDescriptor {
  id: GameModeId
  group: string
  nameKey: string
  descriptionKey: string
  defaultRules: SessionRules
  capabilities: ModeCapabilities
}

/**
 * Single itemized score delta entry returned for turn feedback and review.
 */
export interface ScoreDelta {
  component: ScoringComponent
  delta: number
}

/**
 * Learner-safe active question snapshot projected without answerSchema.
 */
export interface GameQuestionDTO {
  id: string
  sourceQuestionId?: string
  topicId?: string
  topicTitle: string
  orderIndex: number
  type: QuestionType
  content: QuestionContent
  settings: QuestionSettings
  isFlagged?: boolean
}

/**
 * Active solo player score, streak, and timing telemetry.
 */
export interface GamePlayerState {
  id: string
  displayName: string
  status?: string
  remainingLives?: number
  score: number
  streak: number
  bestStreak: number
  correctCount: number
  answeredCount: number
  totalLatencyMs: number
}

/**
 * Compact status item for resolved questions within an active session.
 */
export interface AnsweredSummaryItem {
  sessionQuestionId: string
  orderIndex: number
  skipped: boolean
  timedOut: boolean
  isCorrect: boolean
  correctnessRatio: number
  pointsAwarded: number
}

/**
 * Revealed evaluation and answer feedback returned for an already-settled question under immediateFeedback.
 */
export interface CurrentQuestionFeedback {
  sessionQuestionId: string
  evaluation: EvaluationResult
  pointsAwarded: number
  scoreBreakdown: ScoreDelta[]
  answerSchema?: AnswerSchema
  explanation?: string
}

/**
 * Complete synchronized solo gameplay state snapshot returned by GET /api/v1/sessions/{id}.
 */
export interface GameSessionSnapshot {
  id: string
  quizId?: string
  quizTitle: string
  mode: GameModeId
  rules: SessionRules
  capabilities: ModeCapabilities
  status: SessionStatus
  version: number
  currentQuestionIndex: number
  totalQuestions: number
  awaitingNext: boolean
  hasMoreQuestions: boolean
  serverNow: string
  startedAt?: string
  endedAt?: string
  questionStartedAt?: string
  questionDeadlineAt?: string
  sessionDeadlineAt?: string
  pausedRemainingMs: number
  player: GamePlayerState
  currentQuestion?: GameQuestionDTO
  currentQuestionFeedback?: CurrentQuestionFeedback
  questions?: GameQuestionDTO[]
  drafts?: Record<string, QuestionSubmission>
  checkedFeedback?: Record<string, CurrentQuestionFeedback>
  answeredHistory: AnsweredSummaryItem[]
}

/**
 * Grading response returned by POST /api/v1/sessions/{id}/answers.
 */
export interface SubmitAnswerOutcome {
  idempotentReplay: boolean
  sessionQuestionId: string
  pointsAwarded: number
  scoreBreakdown?: ScoreDelta[]
  evaluation?: EvaluationResult
  answerSchema?: AnswerSchema
  explanation?: string
  session: GameSessionSnapshot
}

/**
 * Payload accepted by POST /api/v1/sessions to launch a solo session.
 */
export interface CreateSessionPayload {
  quizId: string
  mode: GameModeId
  displayName?: string
  rules?: Partial<SessionRules>
}

/**
 * Response returned by POST /api/v1/sessions containing initial state and optional anonymous playerToken.
 */
export interface CreateSessionResponse {
  session: GameSessionSnapshot
  playerToken?: string
}

/**
 * Aggregated post-game KPI summary persisted in game_results.
 */
export interface GameResultSummary {
  totalQuestions: number
  answeredCount: number
  correctCount: number
  partialCount: number
  incorrectCount: number
  skippedCount: number
  timedOutCount: number
  unansweredCount: number
  score: number
  maxPossibleScore: number
  accuracyPercent: number
  bestStreak: number
  totalLatencyMs: number
  avgLatencyMs: number
  durationSec: number
  rank: 'S' | 'A' | 'B' | 'C' | 'D' | string
  eliminated?: boolean
}

/**
 * Per-topic breakdown metrics returned in GET /api/v1/sessions/{id}/result.
 */
export interface TopicBreakdownItem {
  topicId?: string
  topicTitle: string
  totalQuestions: number
  answeredCount: number
  correctCount: number
  accuracyPercent: number
  avgLatencyMs: number
  pointsEarned: number
}

/**
 * Ordered post-game question review record including answer key and user submission.
 */
export interface QuestionReviewItem {
  sessionQuestionId: string
  sourceQuestionId?: string
  orderIndex: number
  topicId?: string
  topicTitle: string
  type: QuestionType
  content: QuestionContent
  answerSchema: AnswerSchema
  settings: QuestionSettings
  explanation: string
  answered: boolean
  skipped: boolean
  timedOut: boolean
  submission?: QuestionSubmission
  isCorrect: boolean
  correctnessRatio: number
  latencyMs: number
  pointsAwarded: number
  isFlagged?: boolean
  scoreBreakdown?: ScoreDelta[]
}

/**
 * Full completed session report returned by GET /api/v1/sessions/{id}/result.
 */
export interface GameResultDetail {
  sessionId: string
  quizId?: string
  quizTitle: string
  mode: GameModeId
  rules: SessionRules
  status: SessionStatus
  startedAt?: string
  endedAt?: string
  summary: GameResultSummary
  topicBreakdown: TopicBreakdownItem[]
  questionReviews: QuestionReviewItem[]
}

/**
 * Historical solo session record returned by GET /api/v1/sessions/history.
 */
export interface GameHistoryItem {
  sessionId: string
  quizId?: string
  quizTitle: string
  mode: GameModeId
  status: SessionStatus
  score: number
  accuracyPercent: number
  correctCount: number
  answeredCount: number
  totalQuestions: number
  rank?: string
  startedAt?: string
  endedAt?: string
  createdAt: string
}

/**
 * Paginated match history envelope from GET /api/v1/sessions/history.
 */
export interface GameHistoryResult {
  items: GameHistoryItem[]
  total: number
}

/**
 * Registered user mastery counts per quiz from GET /api/v1/quizzes/{id}/progress-summary.
 */
export interface QuizProgressSummary {
  quizId: string
  wrongCount: number
  flaggedCount: number
  wrongOrFlaggedCount: number
  masteredCount: number
}

