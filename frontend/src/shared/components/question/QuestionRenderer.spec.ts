import { defineComponent, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import QuestionRenderer from './QuestionRenderer.vue'
import { extractBlankTokens, parseBlankSegments } from './blankTokens'
import type { PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

function makeQuestion(overrides: Partial<PublicQuestionItem>): PublicQuestionItem {
  return {
    id: 'q-1',
    quizId: 'quiz-1',
    type: 'single_choice',
    content: { text: 'Stem', options: [] },
    settings: { difficulty: 'medium', basePoints: 100, timeLimit: 30, partialCredit: false },
    orderIndex: 0,
    ...overrides,
  }
}

describe('blankTokens utility and QuestionRenderer', () => {
  it('extracts deduplicated blank tokens and parses ordered text/blank segments cleanly', () => {
    expect(extractBlankTokens('{{blank_1}} và {{blank_2}} rồi lại {{blank_1}}')).toEqual(['blank_1', 'blank_2'])
    expect(parseBlankSegments('A {{b1}} B {{b2}}.')).toEqual([
      { type: 'text', value: 'A ' },
      { type: 'blank', blankId: 'b1' },
      { type: 'text', value: ' B ' },
      { type: 'blank', blankId: 'b2' },
      { type: 'text', value: '.' },
    ])
  })

  it('renders single_choice and emits { selectedOptionId }', async () => {
    const q = makeQuestion({
      type: 'single_choice',
      content: {
        text: 'Chọn một đáp án',
        options: [
          { id: 'a', text: 'Phương án A' },
          { id: 'b', text: 'Phương án B' },
        ],
      },
    })
    const wrapper = mount(QuestionRenderer, { props: { question: q } })
    const buttons = wrapper.findAll('button[role="radio"]')
    expect(buttons).toHaveLength(2)

    await buttons[1]!.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual({ selectedOptionId: 'b' })
  })

  it('renders multiple_choice and emits toggled { selectedOptionIds }', async () => {
    const q = makeQuestion({
      type: 'multiple_choice',
      content: {
        text: 'Chọn nhiều đáp án',
        options: [
          { id: 'a', text: 'A' },
          { id: 'b', text: 'B' },
          { id: 'c', text: 'C' },
        ],
      },
    })
    let current: QuestionSubmission = { selectedOptionIds: ['a'] }
    const wrapper = mount(QuestionRenderer, {
      props: {
        question: q,
        modelValue: current,
        'onUpdate:modelValue': (val: QuestionSubmission) => {
          current = val
        },
      },
    })
    const checkboxes = wrapper.findAll('button[role="checkbox"]')
    expect(checkboxes).toHaveLength(3)

    await checkboxes[2]!.trigger('click')
    expect(current).toEqual({ selectedOptionIds: ['a', 'c'] })
  })

  it('renders true_false and emits { value }', async () => {
    const q = makeQuestion({
      type: 'true_false',
      content: { text: 'Khẳng định đúng hay sai?' },
    })
    const wrapper = mount(QuestionRenderer, { props: { question: q } })
    const trueBtn = wrapper.find('[data-test="tf-true"]')
    await trueBtn.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual({ value: true })

    const trueSelected = mount(QuestionRenderer, { props: { question: q, modelValue: { value: true } } })
    expect(trueSelected.get('[data-test="tf-true"] svg:not([data-pixel-cursor])').classes()).toContain(
      'text-[var(--cb-primary-solid-fg)]',
    )
    const falseSelected = mount(QuestionRenderer, { props: { question: q, modelValue: { value: false } } })
    expect(falseSelected.get('[data-test="tf-false"] svg:not([data-pixel-cursor])').classes()).toContain(
      'text-[var(--cb-danger-solid-fg)]',
    )
  })

  it('renders short_answer and emits { text }', async () => {
    const q = makeQuestion({
      type: 'short_answer',
      content: { text: 'Thuật ngữ giao dịch ngay?', placeholder: 'Nhập thuật ngữ' },
    })
    const wrapper = mount(QuestionRenderer, { props: { question: q } })
    const input = wrapper.find('input[type="text"]')
    await input.setValue('Tỷ giá giao ngay')
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual({ text: 'Tỷ giá giao ngay' })
  })

  it('renders fill_blank segments/blanks without leaking answers and emits { blanks }', async () => {
    const q = makeQuestion({
      type: 'fill_blank',
      content: {
        template: 'Hợp đồng {{blank_1}} và hợp đồng {{blank_2}}.',
        segments: [
          { type: 'text', value: 'Hợp đồng ' },
          { type: 'blank', blankId: 'blank_1' },
          { type: 'text', value: ' và hợp đồng ' },
          { type: 'blank', blankId: 'blank_2' },
          { type: 'text', value: '.' },
        ],
        blanks: [{ id: 'blank_1' }, { id: 'blank_2' }],
      },
    })
    const Host = defineComponent({
      components: { QuestionRenderer },
      setup() {
        const model = ref<QuestionSubmission>({ blanks: {} })
        return { q, model }
      },
      template: '<QuestionRenderer :question="q" v-model="model" />',
    })
    const wrapper = mount(Host)

    const b1 = wrapper.find('input[data-blank-id="blank_1"]')
    const b2 = wrapper.find('input[data-blank-id="blank_2"]')
    await b1.setValue('Spot')
    await b2.setValue('Forward')
    expect(wrapper.vm.model).toEqual({ blanks: { blank_1: 'Spot', blank_2: 'Forward' } })
  })

  it('renders matching click-to-pair and emits { pairs }', async () => {
    const q = makeQuestion({
      type: 'matching',
      content: {
        text: 'Ghép cặp khái niệm',
        leftItems: [
          { id: 'l1', text: 'Mục L1' },
          { id: 'l2', text: 'Mục L2' },
        ],
        rightItems: [
          { id: 'r1', text: 'Mục R1' },
          { id: 'r2', text: 'Mục R2' },
        ],
      },
    })
    const wrapper = mount(QuestionRenderer, { props: { question: q } })
    await wrapper.find('button[data-left-id="l1"]').trigger('click')
    await wrapper.find('button[data-right-id="r2"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual({ pairs: { l1: 'r2' } })
  })

  it('prevents mutation when disabled and renders accessible evaluation feedback', async () => {
    const q = makeQuestion({
      type: 'single_choice',
      content: {
        text: 'Câu bị khóa',
        options: [
          { id: 'a', text: 'A' },
          { id: 'b', text: 'B' },
        ],
      },
    })
    const wrapper = mount(QuestionRenderer, {
      props: {
        question: q,
        modelValue: { selectedOptionId: 'a' },
        disabled: true,
        result: {
          isCorrect: true,
          correctnessRatio: 1,
          canonicalKey: 'a',
        },
      },
    })

    await wrapper.findAll('button[role="radio"]')[1]!.trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(wrapper.find('[data-test="question-feedback"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="question-feedback"]').classes()).toContain('cb-alert')
    const iconSvg = wrapper.get('[data-test="question-feedback"] svg')
    expect(iconSvg.attributes('viewBox')).toBe('0 0 16 16')
    expect(iconSvg.attributes('shape-rendering')).toBe('crispEdges')
    const selectedSingleBadge = wrapper.get('button[role="radio"][aria-checked="true"] span.cb-mono')
    expect(selectedSingleBadge.classes()).toContain('text-[var(--cb-info-solid-fg)]')
    expect(wrapper.html()).not.toContain('--cb-px-')
  })

  it('renders active pixel cursor marker on checked multiple_choice option and partial-credit cb-alert-warn banner', () => {
    const q = makeQuestion({
      type: 'multiple_choice',
      content: {
        text: 'Chọn hai ý đúng',
        options: [
          { id: 'a', text: 'Ý A' },
          { id: 'b', text: 'Ý B' },
        ],
      },
    })
    const partialWrapper = mount(QuestionRenderer, {
      props: {
        question: q,
        modelValue: { selectedOptionIds: ['a'] },
        result: {
          isCorrect: false,
          correctnessRatio: 0.5,
          canonicalKey: 'a,b',
        },
      },
    })

    const checkedBtn = partialWrapper.findAll('button[role="checkbox"]')[0]!
    expect(checkedBtn.attributes('aria-checked')).toBe('true')
    expect(checkedBtn.find('[data-pixel-cursor="true"]').exists()).toBe(true)
    expect(checkedBtn.findAll('span')[0]!.classes()).toContain('text-[var(--cb-info-solid-fg)]')
    expect(partialWrapper.get('[data-test="question-feedback"]').classes()).toContain('cb-alert-warn')
  })

  it('strips unsafe stem and option media URLs before rendering img elements', () => {
    const q = makeQuestion({
      type: 'single_choice',
      content: {
        text: 'Media security check',
        media: [{ type: 'image/png', url: 'javascript:alert(1)', alt: 'bad' }],
        options: [
          { id: 'a', text: 'Safe', media: { type: 'image/png', url: '/media/ok-img', alt: 'safe' } },
          { id: 'b', text: 'Unsafe', media: { type: 'image/png', url: 'data:text/html,<script>', alt: 'unsafe' } },
        ],
      },
    })
    const wrapper = mount(QuestionRenderer, { props: { question: q } })
    const imgs = wrapper.findAll('img')
    expect(imgs).toHaveLength(1)
    expect(imgs[0]?.attributes('src')).toBe('/media/ok-img')
  })
})

