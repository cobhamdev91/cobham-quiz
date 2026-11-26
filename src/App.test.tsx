// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import App from './App'

describe('TTTDQT Quiz App interactive flows', () => {
  beforeEach(() => {
    window.localStorage.clear()
  })

  afterEach(() => {
    cleanup()
  })

  it('runs practice flow: select topic, answer right/wrong, flag, review summary, and reset', async () => {
    const user = userEvent.setup()
    render(<App />)

    expect(screen.getByText(/Ngân hàng 120 câu trắc nghiệm TTTDQT trong Du lịch/i)).toBeTruthy()
    expect(screen.getByRole('button', { name: /Bắt đầu làm bài \(120 câu\)/i })).toBeTruthy()

    // Select Topic 1 (24 questions)
    await user.click(screen.getByRole('button', { name: /Chủ đề 1/i }))
    const startBtn = screen.getByRole('button', { name: /Bắt đầu làm bài \(24 câu\)/i })
    await user.click(startBtn)

    // Question 1: pick Option A (correct)
    expect(screen.getByText('Tỷ giá hối đoái là gì?')).toBeTruthy()
    await user.click(
      screen.getByRole('radio', { name: /Giá trị của một đồng tiền đối với một đồng tiền khác/i }),
    )
    expect(screen.getByText('Đáp án đúng')).toBeTruthy()
    expect(screen.getByText('Đúng 1/1')).toBeTruthy()

    // Flag Question 1
    await user.click(screen.getByRole('button', { name: /^Đánh dấu$/i }))
    expect(screen.getByRole('button', { name: /^Đã đánh dấu$/i })).toBeTruthy()
    expect(screen.getByRole('button', { name: /Câu 1, đã chọn, đã đánh dấu/i })).toBeTruthy()

    // Next -> Question 2, pick Option A (wrong; B is correct)
    await user.click(screen.getByRole('button', { name: /Câu tiếp theo/i }))
    expect(
      screen.getByText(/Trong hệ thống tỷ giá cố định, tỷ giá hối đoái được duy trì ổn định/i),
    ).toBeTruthy()
    await user.click(
      screen.getByRole('radio', { name: /Bằng việc điều chỉnh cung và cầu của đồng tiền/i }),
    )
    expect(screen.getByText('Chưa đúng')).toBeTruthy()
    expect(screen.getByText('Đáp án đúng')).toBeTruthy()

    // Finish practice early -> Result Summary
    await user.click(screen.getByRole('button', { name: /Kết thúc & Tổng kết/i }))
    expect(screen.getByText('Kết quả bài làm')).toBeTruthy()
    expect(screen.getByRole('button', { name: /Ôn lại 1 câu chưa đúng/i })).toBeTruthy()

    // Back home via ResultSummary button and verify persisted progress & reset
    await user.click(screen.getByRole('button', { name: /^Trang chủ$/i }))
    expect(screen.getByText('Chủ đề 1: Khái niệm cơ bản về Tỷ giá hối đoái & Thị trường ngoại hối')).toBeTruthy()

    await user.click(screen.getByRole('button', { name: /Xóa tiến độ/i }))
    await user.click(screen.getByRole('button', { name: /Xác nhận xóa/i }))
    expect(screen.getByText(/Chưa có lượt làm bài nào/i)).toBeTruthy()
  })

  it('runs exam mode with submit confirmation when questions are unanswered', async () => {
    const user = userEvent.setup()
    render(<App />)

    await user.click(screen.getByRole('button', { name: /Chủ đề 2/i }))
    await user.click(screen.getByRole('button', { name: /Thi thử/i }))
    await user.click(screen.getByRole('button', { name: /Bắt đầu làm bài \(24 câu\)/i }))

    // Select an answer in exam mode (should NOT show instant feedback)
    await user.click(screen.getByRole('radio', { name: /25\.490/i }))
    expect(screen.queryByText('Đáp án đúng')).toBeNull()
    expect(screen.queryByText('Chưa đúng')).toBeNull()

    // Clicking Nộp bài opens unanswered warning modal
    await user.click(screen.getByRole('button', { name: /^Nộp bài$/i }))
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(screen.getByText(/Xác nhận nộp bài\?/i)).toBeTruthy()

    await user.click(screen.getByRole('button', { name: /Vẫn nộp bài/i }))
    expect(screen.getByText('Kết quả bài làm')).toBeTruthy()
  })
})
