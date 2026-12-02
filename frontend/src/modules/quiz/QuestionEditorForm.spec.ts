import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import QuestionEditorForm from './QuestionEditorForm.vue'
import type { EditorQuestionItem } from '@/shared/types/api'

describe('QuestionEditorForm and decomposed editors', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('uses .cb-input / .cb-btn-danger classes and flex-wrap / min-w-0 on choice rows', () => {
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

    const optionInputs = wrapper.findAll('input[type="text"].cb-input')
    expect(optionInputs.length).toBeGreaterThanOrEqual(3)
    expect(optionInputs[0]!.classes()).toContain('min-w-0')
    expect(optionInputs[0]!.element.parentElement?.className).toContain('flex-wrap')

    const removeBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Xóa')
    expect(removeBtn).toBeDefined()
    expect(removeBtn!.classes()).toContain('cb-btn-danger')
  })

  it('deletes matching rows safely while preserving >= 1 item and retains non-incompatible fields across type switches', async () => {
    const matchingQuestion: EditorQuestionItem = {
      id: 'q-match',
      quizId: 'quiz-1',
      type: 'matching',
      content: {
        text: 'Ghép cặp',
        leftItems: [
          { id: 'l1', text: 'Trái 1' },
          { id: 'l2', text: 'Trái 2' },
        ],
        rightItems: [
          { id: 'r1', text: 'Phải 1' },
          { id: 'r2', text: 'Phải 2' },
        ],
      },
      answerSchema: { pairs: { l1: 'r1', l2: 'r2' } },
      settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
      explanation: '',
      orderIndex: 0,
      createdAt: '2026-12-01T10:00:00Z',
      updatedAt: '2026-12-01T10:00:00Z',
    }

    const wrapper = mount(QuestionEditorForm, {
      props: { question: matchingQuestion, topics: [], saving: false },
    })

    const flexInputs = wrapper.findAll('.cb-input.flex-1')
    const flexSelects = wrapper.findAll('.cb-select.flex-1')
    expect(flexInputs.length).toBeGreaterThan(0)
    expect(flexSelects.length).toBeGreaterThan(0)
    for (const el of [...flexInputs, ...flexSelects]) {
      expect(el.classes()).toContain('min-w-0')
    }

    // Delete second left matching row and check cleanup
    await wrapper.get('[data-test="remove-left-item-l2"]').trigger('click')
    expect(wrapper.find('[data-test="remove-left-item-l2"]').exists()).toBe(false)
    // Minimum 1 item cannot be deleted
    const lastLeftDelete = wrapper.get('[data-test="remove-left-item-l1"]')
    expect((lastLeftDelete.element as HTMLButtonElement).disabled).toBe(true)

    // Switch type away and back -> preserves matching rows without data loss
    await wrapper.get('[data-test="question-type-select"]').setValue('true_false')
    await wrapper.get('[data-test="question-type-select"]').setValue('matching')
    expect(wrapper.find('[data-test="remove-left-item-l1"]').exists()).toBe(true)
  })
})
