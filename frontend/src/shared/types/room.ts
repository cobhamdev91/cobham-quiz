import type { QuestionType } from './question'
import type { GameQuestionDTO, GameResultSummary, ScoreDelta, TopicBreakdownItem } from './game'

/** Supported realtime multiplayer room modes. */
export type RoomModeId = 'speed_race' | 'one_vs_one' | 'live_quiz' | 'team_coop'

/** Room lifecycle status. */
export type RoomStatus = 'waiting' | 'playing' | 'completed' | 'closed'

/** Active round phase inside a multiplayer match. */
export type RoundPhase = 'waiting' | 'question_active' | 'question_ended' | 'completed'

/** Answer resolution policy for team_coop matches. */
export type TeamAnswerPolicy = 'consensus_coop' | 'aggregate_battle'

/** Consensus threshold strategy for consensus_coop teams. */
export type ConsensusRule = 'majority_vote' | 'captain_lock'

/** Team score aggregation strategy in aggregate_battle mode. */
export type TeamAggregation = 'sum' | 'avg'

/** Team mode rule configuration. */
export interface TeamConfig {
  teamAnswerPolicy: TeamAnswerPolicy
  consensusRule: ConsensusRule
  teamAggregation: TeamAggregation
  coopTargetScore?: number
  coopTargetAccuracy?: number
}

/** Per-match multiplayer rules synchronized across room participants. */
export interface RoomRules {
  questionTimeLimitSec: number
  shuffleQuestions: boolean
  shuffleOptions: boolean
  questionLimit: number
  topicIds?: string[]
  speedBonusEnabled: boolean
  speedBonusMax: number
  streakBonusEnabled: boolean
  streakStepBonus: number
  streakMaxCap: number
  difficultyMultiplier: boolean
  negativePenalty: number
  minScore: number
  maxLives: number
  stopOnLastSurvivor: boolean
  earlyCloseOnAllSubmitted: boolean
  navigationMode: 'sequential_locked'
  revealTiming: 'on_question_end' | 'on_game_end'
}

/** Composite multiplayer room configuration. */
export interface RoomConfig {
  rules: RoomRules
  teamConfig: TeamConfig
}

/** Room mode preset descriptor returned by GET /api/v1/rooms/modes. */
export interface RoomModeDescriptor {
  id: RoomModeId
  defaultConfig: RoomConfig
}

/** Core room header record. */
export interface RoomRecord {
  id: string
  code: string
  quizId?: string
  quizTitle: string
  hasPasscode: boolean
  networkMode: 'lan' | 'public'
  hostUserId?: string
  hostParticipates: boolean
  isLocked: boolean
  allowLateJoin: boolean
  teamsLocked: boolean
  maxPlayers: number
  mode: RoomModeId
  status: RoomStatus
  activeSessionId?: string
  config: RoomConfig
  createdAt: string
  updatedAt: string
}

/** Active or historical room member record. */
export interface RoomMemberRecord {
  id: string
  roomId: string
  userId?: string
  guestId?: string
  displayName: string
  role: 'host' | 'player'
  status: 'active' | 'left' | 'kicked'
  teamId?: string
  isReady: boolean
  online: boolean
  lastSeenAt: string
  disconnectedAt?: string
  joinedAt: string
}

/** Team roster record inside team_coop rooms. */
export interface RoomTeamRecord {
  id: string
  roomId: string
  name: string
  color: string
  orderIndex: number
  captainMemberId?: string
  score: number
  streak: number
  remainingLives: number
  status: 'active' | 'eliminated'
  createdAt: string
}

/** Authoritative match state record nested inside room snapshots. */
export interface RoomSessionRecord {
  id: string
  roomId: string
  quizId?: string
  quizTitle: string
  hostUserId?: string
  mode: RoomModeId
  rules: RoomConfig
  status: string
  roundPhase: RoundPhase
  version: number
  currentQuestionIndex: number
  totalQuestions: number
  startedAt?: string
  endedAt?: string
  questionStartedAt?: string
  questionDeadlineAt?: string
  questionEndedAt?: string
  forfeitedByMemberId?: string
}

/** Live leaderboard row for individual players. */
export interface PublicLeaderboardEntry {
  rank: number
  memberId: string
  displayName: string
  teamId?: string
  score: number
  streak: number
  bestStreak: number
  remainingLives: number
  status: string
  correctCount: number
  answeredCount: number
  totalLatencyMs: number
  hasSubmitted: boolean
}

/** Live leaderboard row for teams. */
export interface PublicTeamLeaderboardEntry {
  rank: number
  teamId: string
  name: string
  color: string
  score: number
  streak: number
  remainingLives: number
  status: 'active' | 'eliminated'
  memberCount: number
  submittedCount: number
}

/** Ephemeral teammate draft selection shared inside a team channel. */
export interface TeamDraftEntry {
  memberId: string
  displayName: string
  teamId: string
  submission: unknown
  canonicalKey: string
  updatedAt: string
}

/** Answer option aggregation bucket displayed during live reveal. */
export interface OptionHistogramItem {
  key: string
  count: number
}

/** Personal question outcome shown on round reveal. */
export interface MemberQuestionOutcome {
  memberId: string
  isCorrect: boolean
  correctnessRatio: number
  pointsDelta: number
  scoreBreakdown?: ScoreDelta[]
  newScore: number
  newStreak: number
  remainingLives: number
  eliminated: boolean
  timedOut: boolean
}

/** Consensus team outcome shown on round reveal. */
export interface TeamQuestionOutcome {
  teamId: string
  lockedBy: string
  submission?: unknown
  isCorrect: boolean
  correctnessRatio: number
  pointsDelta: number
  scoreBreakdown?: ScoreDelta[]
  newScore: number
  newStreak: number
  remainingLives: number
  eliminated: boolean
}

/** Round reveal broadcast envelope. */
export interface QuestionRevealPayload {
  questionIndex: number
  questionId: string
  explanation?: string
  answerSchema: unknown
  optionCounts?: OptionHistogramItem[]
  yourResult?: MemberQuestionOutcome
  teamOutcome?: TeamQuestionOutcome
  nextQuestionAt?: string
}

/** Per-room network discovery & QR join links. */
export interface NetworkJoinInfo {
  networkMode: 'lan' | 'public'
  joinBaseUrl: string
  joinUrl: string
  lanJoinUrl?: string
  publicJoinUrl?: string
  needsHostIpConfirmation: boolean
  hostIp?: string
  port?: number
}

/** Unified synchronized room snapshot returned over REST and WebSocket. */
export interface PublicRoomSnapshot {
  serverTime: string
  room: RoomRecord
  members: RoomMemberRecord[]
  teams: RoomTeamRecord[]
  currentMember?: RoomMemberRecord
  requiresPasscode?: boolean
  session?: RoomSessionRecord
  currentQuestion?: GameQuestionDTO
  leaderboard?: PublicLeaderboardEntry[]
  teamLeaderboard?: PublicTeamLeaderboardEntry[]
  teamDrafts?: TeamDraftEntry[]
  submittedCount: number
  activePlayerCount: number
  mySubmitted: boolean
  lastReveal?: QuestionRevealPayload
  networkInfo: NetworkJoinInfo
}

/** Room authentication payload returned by createRoom and joinRoom. */
export interface RoomAuthResponse {
  room: PublicRoomSnapshot
  member: RoomMemberRecord
  memberToken: string
}

/** Public directory listing entry for open rooms. */
export interface RoomDirectoryItem {
  id: string
  code: string
  quizId?: string
  quizTitle: string
  mode: RoomModeId
  networkMode?: 'lan' | 'public'
  hostName: string
  status: RoomStatus
  memberCount: number
  maxPlayers: number
  hasPasscode: boolean
  allowLateJoin: boolean
  createdAt: string
}

/** Paginated public room directory response. */
export interface RoomDirectoryResult {
  items: RoomDirectoryItem[]
  total: number
  limit: number
  offset: number
}

/** Ordered question review record inside final multiplayer results. */
export interface RoomQuestionReviewItem {
  questionId: string
  orderIndex: number
  type: QuestionType
  topicTitle?: string
  content: Record<string, unknown>
  answerSchema: Record<string, unknown>
  explanation?: string
  optionCounts?: OptionHistogramItem[]
  yourSubmission?: unknown
  isCorrect?: boolean
  correctnessRatio?: number
  pointsAwarded: number
  latencyMs: number
  timedOut: boolean
}

/** Final multiplayer result summary returned on completion. */
export interface RoomResultDetail {
  roomId: string
  roomCode: string
  sessionId: string
  quizTitle: string
  mode: RoomModeId
  hostParticipates: boolean
  completedAt: string
  forfeitedByMemberId?: string
  coopTargetMet?: boolean
  summary: GameResultSummary
  rankings: PublicLeaderboardEntry[]
  teamRankings?: PublicTeamLeaderboardEntry[]
  topicBreakdown: TopicBreakdownItem[]
  questionReviews: RoomQuestionReviewItem[]
}

/** Historical multiplayer match item returned by GET /api/v1/rooms/history. */
export interface RoomHistoryItem {
  roomId: string
  roomCode: string
  sessionId: string
  quizId?: string
  quizTitle: string
  mode: RoomModeId
  status: string
  score: number
  rankPosition: number
  totalPlayers: number
  correctCount: number
  answeredCount: number
  totalQuestions: number
  startedAt?: string
  endedAt?: string
  createdAt: string
}

/** Paginated multiplayer match history response. */
export interface RoomHistoryResult {
  items: RoomHistoryItem[]
  total: number
  limit: number
  offset: number
}

/** Request payload for POST /api/v1/rooms. */
export interface CreateRoomRequest {
  quizId: string
  mode: RoomModeId
  config?: Partial<RoomConfig>
  passcode?: string
  networkMode?: 'lan' | 'public'
  hostParticipates?: boolean
  allowLateJoin?: boolean
  maxPlayers?: number
  displayName?: string
}

/** Request payload for POST /api/v1/rooms/join. */
export interface JoinRoomRequest {
  code: string
  nickname?: string
  passcode?: string
  memberToken?: string
}

/** Request payload for POST /api/v1/rooms/{id}/teams. */
export interface ManageTeamsRequest {
  action: 'create' | 'join' | 'auto_assign' | 'set_captain'
  teamId?: string
  memberId?: string
  name?: string
  color?: string
  count?: number
}

/** Quick teammate signal broadcast envelope. */
export interface TeamSignalEventPayload {
  teamId: string
  memberId: string
  displayName: string
  signal: string
}

/** Canonical typed WebSocket frame exchanged over /ws. */
export interface RoomWSEnvelope<T = unknown> {
  event: string
  version: number
  roomId: string
  sessionId?: string
  sequence: number
  serverTime: string
  payload: T
}

