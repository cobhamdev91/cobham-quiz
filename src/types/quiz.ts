export interface Topic {
  id: number
  title: string
  description: string
}

export interface Question {
  id: number
  topicId: number
  topicTitle: string
  question: string
  options: string[]
  correctIndex: number
}

export interface QuestionBank {
  courseTitle: string
  courseCode: string
  topics: Topic[]
  questions: Question[]
}

export type QuizMode = 'practice' | 'exam'

export type QuizScope = 'all' | 'topic' | 'wrong' | 'flagged'

export interface QuizConfig {
  scope: QuizScope
  topicId: number
  mode: QuizMode
  shuffleQuestions: boolean
  shuffleOptions: boolean
  examMinutes: number
}

export interface PreparedQuestion extends Question {
  orderIndex: number
}

export interface TopicScoreBreakdown {
  topicId: number
  topicTitle: string
  total: number
  answered: number
  correct: number
}

export interface ScoreReport {
  total: number
  answered: number
  correct: number
  wrong: number
  unanswered: number
  wrongIds: number[]
  answeredWrongIds: number[]
  unansweredIds: number[]
  correctIds: number[]
  percentage: number
  scoreOutOf10: number
  byTopic: TopicScoreBreakdown[]
}

export interface AttemptSummary {
  id: string
  timestamp: number
  mode: QuizMode
  scopeLabel: string
  total: number
  correct: number
  scoreOutOf10: number
  elapsedSeconds: number
}

export interface ProgressData {
  wrongIds: number[]
  flaggedIds: number[]
  masteredIds: number[]
  history: AttemptSummary[]
}
