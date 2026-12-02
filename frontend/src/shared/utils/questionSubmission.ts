import type { QuestionSubmission } from '@/shared/types/index'

/**
 * Validates whether a learner submission satisfies required non-empty fields for its question type.
 */
export function isSubmissionComplete(
  questionType: string | undefined,
  submission: QuestionSubmission | undefined,
): boolean {
  const raw = submission as Record<string, unknown> | undefined
  if (!raw || !questionType) {
    return false
  }
  switch (questionType) {
    case 'single_choice':
      return typeof raw.selectedOptionId === 'string' && raw.selectedOptionId.trim().length > 0
    case 'multiple_choice':
      return Array.isArray(raw.selectedOptionIds) && raw.selectedOptionIds.length > 0
    case 'true_false':
      return typeof raw.value === 'boolean'
    case 'short_answer':
      return typeof raw.text === 'string' && raw.text.trim().length > 0
    case 'fill_blank': {
      const blanks = (raw.blanks as Record<string, string> | undefined) ?? {}
      const values = Object.values(blanks)
      return values.length > 0 && values.every((val) => typeof val === 'string' && val.trim().length > 0)
    }
    case 'matching': {
      const pairs = (raw.pairs as Record<string, string> | undefined) ?? {}
      return Object.keys(pairs).length > 0
    }
    default:
      return true
  }
}

/**
 * Extracts readable prompt text from canonical text or fill-blank template payloads.
 */
export function extractQuestionPrompt(content: unknown): string {
  if (!content || typeof content !== 'object') {
    return ''
  }
  const c = content as { text?: string; template?: string }
  return c.text ?? c.template ?? ''
}

