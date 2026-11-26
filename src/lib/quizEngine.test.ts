import { describe, expect, it } from 'vitest'
import bankData from '../data/questions.json'
import type { QuestionBank, QuizConfig } from '../types/quiz'
import { buildSessionQuestions, calculateScore, formatDuration, shuffleArray } from './quizEngine'

const bank = bankData as QuestionBank

const baseConfig: QuizConfig = {
  scope: 'all',
  topicId: 1,
  mode: 'practice',
  shuffleQuestions: false,
  shuffleOptions: false,
  examMinutes: 45,
}

describe('120-question bank integrity', () => {
  it('contains exactly 120 questions across 5 topics (24 each)', () => {
    expect(bank.topics).toHaveLength(5)
    expect(bank.questions).toHaveLength(120)

    const ids = bank.questions.map((q) => q.id)
    expect(ids).toEqual(Array.from({ length: 120 }, (_, i) => i + 1))

    for (const topic of bank.topics) {
      const count = bank.questions.filter((q) => q.topicId === topic.id).length
      expect(count).toBe(24)
    }
  })

  it('has 4 clean options and valid correctIndex for every question', () => {
    for (const q of bank.questions) {
      expect(q.question.trim().length).toBeGreaterThan(5)
      expect(q.question).not.toMatch(/^Câu\s+\d+:/)
      expect(q.options).toHaveLength(4)
      for (const opt of q.options) {
        expect(opt.trim().length).toBeGreaterThan(0)
        expect(opt).not.toMatch(/^[a-dA-D]\)\s/)
      }
      expect(q.correctIndex).toBeGreaterThanOrEqual(0)
      expect(q.correctIndex).toBeLessThanOrEqual(3)
    }
  })
})

describe('quizEngine', () => {
  it('filters questions by topic, wrongIds, and flaggedIds', () => {
    const topic2 = buildSessionQuestions(
      bank.questions,
      { ...baseConfig, scope: 'topic', topicId: 2 },
      { wrongIds: [], flaggedIds: [] },
    )
    expect(topic2).toHaveLength(24)
    expect(topic2.every((q) => q.topicId === 2)).toBe(true)

    const wrongOnly = buildSessionQuestions(
      bank.questions,
      { ...baseConfig, scope: 'wrong' },
      { wrongIds: [5, 25, 99], flaggedIds: [] },
    )
    expect(wrongOnly.map((q) => q.id)).toEqual([5, 25, 99])

    const flaggedOnly = buildSessionQuestions(
      bank.questions,
      { ...baseConfig, scope: 'flagged' },
      { wrongIds: [], flaggedIds: [12, 79] },
    )
    expect(flaggedOnly.map((q) => q.id)).toEqual([12, 79])
  })

  it('remaps correctIndex accurately when shuffling options', () => {
    const sample = bank.questions.slice(0, 15)
    let seed = 42
    const deterministicRng = () => {
      seed = (seed * 1664525 + 1013904223) % 4294967296
      return seed / 4294967296
    }

    const prepared = buildSessionQuestions(
      sample,
      { ...baseConfig, shuffleQuestions: true, shuffleOptions: true },
      { wrongIds: [], flaggedIds: [] },
      deterministicRng,
    )

    expect(prepared).toHaveLength(15)
    for (const pq of prepared) {
      const original = sample.find((q) => q.id === pq.id)!
      expect(pq.options[pq.correctIndex]).toBe(original.options[original.correctIndex])
      expect([...pq.options].sort()).toEqual([...original.options].sort())
    }
  })

  it('does not mutate input array during shuffleArray', () => {
    const original = [1, 2, 3, 4]
    const result = shuffleArray(original, () => 0.1)
    expect(original).toEqual([1, 2, 3, 4])
    expect(result).toHaveLength(4)
  })

  it('computes accurate score, answeredWrongIds, unansweredIds, and topic breakdown', () => {
    const prepared = buildSessionQuestions(
      [bank.questions[0], bank.questions[1], bank.questions[24]],
      baseConfig,
      { wrongIds: [], flaggedIds: [] },
    )
    const answers: Record<number, number> = {
      [prepared[0].id]: prepared[0].correctIndex,
      [prepared[1].id]: (prepared[1].correctIndex + 1) % 4,
    }

    const report = calculateScore(prepared, answers)
    expect(report.total).toBe(3)
    expect(report.answered).toBe(2)
    expect(report.unanswered).toBe(1)
    expect(report.correct).toBe(1)
    expect(report.wrong).toBe(2)
    expect(report.wrongIds).toEqual([prepared[1].id, prepared[2].id])
    expect(report.answeredWrongIds).toEqual([prepared[1].id])
    expect(report.unansweredIds).toEqual([prepared[2].id])
    expect(report.correctIds).toEqual([prepared[0].id])
    expect(report.percentage).toBe(33)
    expect(report.scoreOutOf10).toBe(3.3)
    expect(report.byTopic).toEqual([
      {
        topicId: 1,
        topicTitle: bank.topics[0].title,
        total: 2,
        answered: 2,
        correct: 1,
      },
      {
        topicId: 2,
        topicTitle: bank.topics[1].title,
        total: 1,
        answered: 0,
        correct: 0,
      },
    ])
  })

  it('formats durations cleanly in mm:ss', () => {
    expect(formatDuration(0)).toBe('00:00')
    expect(formatDuration(59)).toBe('00:59')
    expect(formatDuration(65)).toBe('01:05')
    expect(formatDuration(2700)).toBe('45:00')
    expect(formatDuration(-5)).toBe('00:00')
  })
})
