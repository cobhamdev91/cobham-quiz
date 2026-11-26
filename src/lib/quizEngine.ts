import type {
  PreparedQuestion,
  ProgressData,
  Question,
  QuizConfig,
  ScoreReport,
  TopicScoreBreakdown,
} from '../types/quiz'

export const OPTION_LETTERS = ['A', 'B', 'C', 'D'] as const

/**
 * Return a new array shuffled via Fisher-Yates without mutating the input.
 */
export function shuffleArray<T>(items: readonly T[], rng: () => number = Math.random): T[] {
  const copy = [...items]
  for (let i = copy.length - 1; i > 0; i -= 1) {
    const j = Math.floor(rng() * (i + 1))
    const tmp = copy[i]
    copy[i] = copy[j]
    copy[j] = tmp
  }
  return copy
}

/**
 * Filter questions by scope and optionally shuffle question order and options.
 * Preserves the exact correct answer mapping when options are shuffled.
 */
export function buildSessionQuestions(
  allQuestions: readonly Question[],
  config: QuizConfig,
  progress: Pick<ProgressData, 'wrongIds' | 'flaggedIds'>,
  rng: () => number = Math.random,
): PreparedQuestion[] {
  const wrongSet = new Set(progress.wrongIds)
  const flaggedSet = new Set(progress.flaggedIds)

  const filtered = allQuestions.filter((q) => {
    switch (config.scope) {
      case 'all':
        return true
      case 'topic':
        return q.topicId === config.topicId
      case 'wrong':
        return wrongSet.has(q.id)
      case 'flagged':
        return flaggedSet.has(q.id)
    }
  })

  const ordered = config.shuffleQuestions ? shuffleArray(filtered, rng) : [...filtered]

  return ordered.map((q, idx) => {
    if (!config.shuffleOptions) {
      return {
        ...q,
        options: [...q.options],
        orderIndex: idx,
      }
    }

    const indexed = q.options.map((text, originalIdx) => ({
      text,
      isCorrect: originalIdx === q.correctIndex,
    }))
    const shuffledOptions = shuffleArray(indexed, rng)
    const newCorrectIndex = shuffledOptions.findIndex((item) => item.isCorrect)

    return {
      ...q,
      options: shuffledOptions.map((item) => item.text),
      correctIndex: newCorrectIndex,
      orderIndex: idx,
    }
  })
}

/**
 * Compute overall score, answered-wrong/unanswered/correct IDs, and topic breakdown.
 */
export function calculateScore(
  questions: readonly PreparedQuestion[],
  answers: Readonly<Record<number, number>>,
): ScoreReport {
  const total = questions.length
  let answered = 0
  let correct = 0
  const wrongIds: number[] = []
  const answeredWrongIds: number[] = []
  const unansweredIds: number[] = []
  const correctIds: number[] = []
  const topicMap = new Map<number, TopicScoreBreakdown>()

  for (const q of questions) {
    let bucket = topicMap.get(q.topicId)
    if (!bucket) {
      bucket = {
        topicId: q.topicId,
        topicTitle: q.topicTitle,
        total: 0,
        answered: 0,
        correct: 0,
      }
      topicMap.set(q.topicId, bucket)
    }
    bucket.total += 1

    const selected = answers[q.id]
    if (selected === undefined) {
      wrongIds.push(q.id)
      unansweredIds.push(q.id)
      continue
    }

    answered += 1
    bucket.answered += 1

    if (selected === q.correctIndex) {
      correct += 1
      bucket.correct += 1
      correctIds.push(q.id)
    } else {
      wrongIds.push(q.id)
      answeredWrongIds.push(q.id)
    }
  }

  const wrong = total - correct
  const unanswered = total - answered
  const percentage = total === 0 ? 0 : Math.round((correct / total) * 100)
  const scoreOutOf10 = total === 0 ? 0 : Math.round(((correct / total) * 10) * 10) / 10

  const byTopic = Array.from(topicMap.values()).sort((a, b) => a.topicId - b.topicId)

  return {
    total,
    answered,
    correct,
    wrong,
    unanswered,
    wrongIds,
    answeredWrongIds,
    unansweredIds,
    correctIds,
    percentage,
    scoreOutOf10,
    byTopic,
  }
}

/**
 * Format seconds into mm:ss (e.g. 65 -> "01:05").
 */
export function formatDuration(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds))
  const minutes = Math.floor(safe / 60)
  const seconds = safe % 60
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`
}
