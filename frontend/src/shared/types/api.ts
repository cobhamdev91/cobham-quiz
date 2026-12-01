/**
 * Registration workflow modes configured by system administrators.
 */
export type RegistrationMode = 'open' | 'closed' | 'approval'

/**
 * Account roles supported across the platform.
 */
export type AccountRole = 'player' | 'creator' | 'admin'

/**
 * Session role including ephemeral guest participants.
 */
export type SessionRole = AccountRole | 'guest'

/**
 * Lifecycle statuses for registered accounts.
 */
export type AccountStatus = 'active' | 'pending' | 'disabled'

/**
 * Per-role capability flags enforced on backend endpoints.
 */
export interface RolePermissions {
  canCreateQuiz: boolean
  canHostRoom: boolean
  canPlayPublicSolo: boolean
}

/**
 * Normalized frontend representation of the platform AccessPolicy.
 */
export interface AccessPolicy {
  registrationMode: RegistrationMode
  defaultRegisteredRole: 'player' | 'creator'
  allowGuestJoin: boolean
  allowAnonymousSolo: boolean
  roleCapabilities: {
    player: RolePermissions
    creator: RolePermissions
  }
}

/**
 * Raw snake_case wire format of AccessPolicy exchanged with the Go API.
 */
export interface AccessPolicyWire {
  registration_mode: RegistrationMode
  default_registered_role: 'player' | 'creator'
  allow_guest_join: boolean
  allow_anonymous_solo: boolean
  role_capabilities: {
    player: {
      can_create_quiz: boolean
      can_host_room: boolean
      can_play_public_solo: boolean
    }
    creator: {
      can_create_quiz: boolean
      can_host_room: boolean
      can_play_public_solo: boolean
    }
  }
}

/**
 * Network discovery response from GET /api/v1/system/network-info.
 */
export interface NetworkInfo {
  networkMode: 'lan' | 'public'
  joinBaseUrl: string
  needsHostIpConfirmation: boolean
  hostIp?: string
  port?: number
}

/**
 * Public quiz category record.
 */
export interface CategoryItem {
  id: string
  slug: string
  name: string
  description: string
  orderIndex: number
  isActive?: boolean
}

/**
 * Authenticated registered user or guest principal stored in Pinia auth state.
 */
export interface AuthUser {
  id: string
  email?: string
  username?: string
  role: SessionRole
  status?: AccountStatus
  isGuest: boolean
  guestName?: string
  roomCode?: string
  capabilities: Record<string, boolean>
}

/**
 * Admin user list row including ownership and participation summary counts.
 */
export interface AdminUserItem {
  id: string
  email: string
  username: string
  role: AccountRole
  status: AccountStatus
  quizzesOwned: number
  sessionsPlayed: number
  createdAt: string
  updatedAt: string
}

/**
 * Admin governance audit log event.
 */
export interface AuditLogItem {
  id: string
  actorId?: string
  actorUsername: string
  actorEmail: string
  action: string
  targetId: string
  payload: Record<string, unknown>
  createdAt: string
}

/**
 * Converts a wire-format snake_case AccessPolicy into camelCase frontend state.
 */
export function mapAccessPolicyFromWire(wire: AccessPolicyWire): AccessPolicy {
  return {
    registrationMode: wire.registration_mode,
    defaultRegisteredRole: wire.default_registered_role,
    allowGuestJoin: wire.allow_guest_join,
    allowAnonymousSolo: wire.allow_anonymous_solo,
    roleCapabilities: {
      player: {
        canCreateQuiz: wire.role_capabilities.player.can_create_quiz,
        canHostRoom: wire.role_capabilities.player.can_host_room,
        canPlayPublicSolo: wire.role_capabilities.player.can_play_public_solo,
      },
      creator: {
        canCreateQuiz: wire.role_capabilities.creator.can_create_quiz,
        canHostRoom: wire.role_capabilities.creator.can_host_room,
        canPlayPublicSolo: wire.role_capabilities.creator.can_play_public_solo,
      },
    },
  }
}

/**
 * Converts a camelCase AccessPolicy into the backend snake_case JSON payload.
 */
export function mapAccessPolicyToWire(policy: AccessPolicy): AccessPolicyWire {
  return {
    registration_mode: policy.registrationMode,
    default_registered_role: policy.defaultRegisteredRole,
    allow_guest_join: policy.allowGuestJoin,
    allow_anonymous_solo: policy.allowAnonymousSolo,
    role_capabilities: {
      player: {
        can_create_quiz: policy.roleCapabilities.player.canCreateQuiz,
        can_host_room: policy.roleCapabilities.player.canHostRoom,
        can_play_public_solo: policy.roleCapabilities.player.canPlayPublicSolo,
      },
      creator: {
        can_create_quiz: policy.roleCapabilities.creator.canCreateQuiz,
        can_host_room: policy.roleCapabilities.creator.canHostRoom,
        can_play_public_solo: policy.roleCapabilities.creator.canPlayPublicSolo,
      },
    },
  }
}

/**
 * Returns default client-side AccessPolicy values prior to hydration.
 */
export function createDefaultAccessPolicy(): AccessPolicy {
  return {
    registrationMode: 'open',
    defaultRegisteredRole: 'player',
    allowGuestJoin: true,
    allowAnonymousSolo: true,
    roleCapabilities: {
      player: {
        canCreateQuiz: false,
        canHostRoom: true,
        canPlayPublicSolo: true,
      },
      creator: {
        canCreateQuiz: true,
        canHostRoom: true,
        canPlayPublicSolo: true,
      },
    },
  }
}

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


