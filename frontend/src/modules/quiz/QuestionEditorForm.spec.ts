import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import QuestionEditorForm from './QuestionEditorForm.vue'
import type { EditorQuestionItem } from '@/shared/types/api'

describe('QuestionEditorForm', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('uses accessible dark crimson contrast and responsive flex-wrap / min-w-0 on choice rows', () => {
    const choiceQuestion: EditorQuestionItem = {
      id: 'q-choice',
      quizId: 'quiz-1',
      type: 'single_choice',
      content: {
        text: 'Chọn đáp án đúng',
        options: [
          { id: 'a', text: 'A' },
          { id: 'b', text: 'B' },
          { id: 'c', text: 'C' },
        ],
      },
      answerSchema: { correctOptionId: 'a' },
      settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
      explanation: '',
      orderIndex: 0,
      createdAt: '2026-12-01T10:00:00Z',
      updatedAt: '2026-12-01T10:00:00Z',
    }

    const wrapper = mount(QuestionEditorForm, {
      props: { question: choiceQuestion, topics: [], saving: false },
    })

    const optionInputs = wrapper.findAll('input[type="text"].gba-input')
    expect(optionInputs.length).toBeGreaterThanOrEqual(3)
    expect(optionInputs[0]!.classes()).toContain('min-w-0')
    expect(optionInputs[0]!.element.parentElement?.className).toContain('flex-wrap')

    const removeBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Xóa')
    expect(removeBtn).toBeDefined()
    expect(removeBtn!.classes()).not.toContain('text-[#DC2626]')
    expect(removeBtn!.classes()).toContain('text-[#991B1B]')
  })

  it('applies min-w-0 to matching flex-1 inputs and selects', () => {
    const matchingQuestion: EditorQuestionItem = {
      id: 'q-match',
      quizId: 'quiz-1',
      type: 'matching',
      content: {
        text: 'Ghép cặp',
        leftItems: [{ id: 'l1', text: 'Trái 1' }],
        rightItems: [{ id: 'r1', text: 'Phải 1' }],
      },
      answerSchema: { pairs: { l1: 'r1' } },
      settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
      explanation: '',
      orderIndex: 0,
      createdAt: '2026-12-01T10:00:00Z',
      updatedAt: '2026-12-01T10:00:00Z',
    }

    const wrapper = mount(QuestionEditorForm, {
      props: { question: matchingQuestion, topics: [], saving: false },
    })

    const flexInputs = wrapper.findAll('.gba-input.flex-1')
    const flexSelects = wrapper.findAll('.gba-select.flex-1')
    expect(flexInputs.length).toBeGreaterThan(0)
    expect(flexSelects.length).toBeGreaterThan(0)
    for (const el of [...flexInputs, ...flexSelects]) {
      expect(el.classes()).toContain('min-w-0')
    }
  })
})
