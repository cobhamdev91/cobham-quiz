import { describe, expect, it } from 'vitest'
import { extractQuestionPrompt, isSubmissionComplete } from './questionSubmission'

describe('questionSubmission helpers', () => {
  it('validates completeness across all 6 question types cleanly', () => {
    expect(isSubmissionComplete('single_choice', { selectedOptionId: 'a' })).toBe(true)
    expect(isSubmissionComplete('single_choice', { selectedOptionId: '  ' })).toBe(false)
    expect(isSubmissionComplete('multiple_choice', { selectedOptionIds: ['a'] })).toBe(true)
    expect(isSubmissionComplete('multiple_choice', { selectedOptionIds: [] })).toBe(false)
    expect(isSubmissionComplete('true_false', { value: false })).toBe(true)
    expect(isSubmissionComplete('short_answer', { text: 'Hà Nội' })).toBe(true)
    expect(isSubmissionComplete('short_answer', { text: '   ' })).toBe(false)
    expect(isSubmissionComplete('fill_blank', { blanks: { b1: 'GDP' } })).toBe(true)
    expect(isSubmissionComplete('fill_blank', { blanks: { b1: '' } })).toBe(false)
    expect(isSubmissionComplete('matching', { pairs: { l1: 'r1' } })).toBe(true)
    expect(isSubmissionComplete('matching', { pairs: {} })).toBe(false)
    expect(isSubmissionComplete('single_choice', undefined)).toBe(false)
  })

  it('extracts text or fill_blank template prompt safely', () => {
    expect(extractQuestionPrompt({ text: 'Câu hỏi' })).toBe('Câu hỏi')
    expect(extractQuestionPrompt({ template: 'Điền {{b1}}' })).toBe('Điền {{b1}}')
    expect(extractQuestionPrompt(null)).toBe('')
  })
})

