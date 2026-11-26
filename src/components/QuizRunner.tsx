import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Bookmark,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock,
  Flame,
  Grid,
  Send,
  XCircle,
} from 'lucide-react'
import { formatDuration, OPTION_LETTERS } from '../lib/quizEngine'
import type { PreparedQuestion, QuizConfig } from '../types/quiz'

interface QuizRunnerProps {
  questions: PreparedQuestion[]
  config: QuizConfig
  answers: Record<number, number>
  flaggedIds: number[]
  elapsedSeconds: number
  onSelectAnswer: (questionId: number, optionIndex: number) => void
  onToggleFlag: (questionId: number) => void
  onTickElapsed: () => void
  onFinish: () => void
}

export function QuizRunner({
  questions,
  config,
  answers,
  flaggedIds,
  elapsedSeconds,
  onSelectAnswer,
  onToggleFlag,
  onTickElapsed,
  onFinish,
}: QuizRunnerProps) {
  const [currentIdx, setCurrentIdx] = useState(0)
  const [showNavMobile, setShowNavMobile] = useState(false)
  const [showSubmitConfirm, setShowSubmitConfirm] = useState(false)
  const finishedRef = useRef(false)

  const currentQuestion = questions[currentIdx]
  const total = questions.length
  const answeredCount = questions.filter((q) => answers[q.id] !== undefined).length
  const unansweredCount = total - answeredCount

  // Exam timer countdown
  const examTotalSeconds = config.examMinutes * 60
  const remainingSeconds = Math.max(0, examTotalSeconds - elapsedSeconds)

  useEffect(() => {
    const timer = window.setInterval(() => {
      onTickElapsed()
    }, 1000)
    return () => window.clearInterval(timer)
  }, [onTickElapsed])

  useEffect(() => {
    if (config.mode === 'exam' && remainingSeconds === 0 && !finishedRef.current) {
      finishedRef.current = true
      onFinish()
    }
  }, [config.mode, remainingSeconds, onFinish])

  // Practice mode streak & running score
  let practiceCorrect = 0
  let practiceStreak = 0
  if (config.mode === 'practice') {
    for (const q of questions) {
      const sel = answers[q.id]
      if (sel !== undefined) {
        if (sel === q.correctIndex) {
          practiceCorrect += 1
          practiceStreak += 1
        } else {
          practiceStreak = 0
        }
      }
    }
  }

  const handleRequestSubmit = useCallback(() => {
    if (config.mode === 'exam' && unansweredCount > 0) {
      setShowSubmitConfirm(true)
      return
    }
    onFinish()
  }, [config.mode, unansweredCount, onFinish])

  const goPrev = useCallback(() => {
    setCurrentIdx((idx) => Math.max(0, idx - 1))
  }, [])

  const goNext = useCallback(() => {
    if (currentIdx < total - 1) {
      setCurrentIdx((idx) => idx + 1)
    }
  }, [currentIdx, total])

  // Keyboard shortcuts: 1-4 / A-D to select, ArrowLeft/Right/Enter to navigate, F to flag
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (showSubmitConfirm) {
        if (e.key === 'Escape') setShowSubmitConfirm(false)
        return
      }
      const target = e.target as HTMLElement | null
      if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return
      if (e.metaKey || e.ctrlKey || e.altKey) return
      if (!currentQuestion) return

      const keyLower = e.key.toLowerCase()
      const keyMap: Record<string, number> = {
        '1': 0,
        '2': 1,
        '3': 2,
        '4': 3,
        a: 0,
        b: 1,
        c: 2,
        d: 3,
      }

      if (keyLower in keyMap) {
        const optIdx = keyMap[keyLower]
        const alreadyLocked =
          config.mode === 'practice' && answers[currentQuestion.id] !== undefined
        if (!alreadyLocked) {
          e.preventDefault()
          onSelectAnswer(currentQuestion.id, optIdx)
        }
      } else if (e.key === 'ArrowRight' || (e.key === 'Enter' && target?.tagName !== 'BUTTON')) {
        e.preventDefault()
        if (currentIdx < total - 1) {
          goNext()
        } else {
          handleRequestSubmit()
        }
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault()
        goPrev()
      } else if (keyLower === 'f') {
        e.preventDefault()
        onToggleFlag(currentQuestion.id)
      }
    }

    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [
    answers,
    config.mode,
    currentIdx,
    currentQuestion,
    goNext,
    goPrev,
    handleRequestSubmit,
    onSelectAnswer,
    onToggleFlag,
    showSubmitConfirm,
    total,
  ])

  if (!currentQuestion) return null

  const selectedOption = answers[currentQuestion.id]
  const isAnswered = selectedOption !== undefined
  const isFlagged = flaggedIds.includes(currentQuestion.id)
  const isLocked = config.mode === 'practice' && isAnswered
  const progressPct = Math.round((answeredCount / total) * 100)

  const timerColor =
    config.mode === 'exam' && remainingSeconds <= 60
      ? 'border-rose-300 bg-rose-50 text-rose-700'
      : config.mode === 'exam' && remainingSeconds <= 300
        ? 'border-amber-300 bg-amber-50 text-amber-800'
        : 'border-slate-200 bg-white text-slate-700'

  const navigatorGrid = (
    <div className="grid grid-cols-6 gap-1.5 sm:grid-cols-8 lg:grid-cols-5">
      {questions.map((q, idx) => {
        const sel = answers[q.id]
        const qAnswered = sel !== undefined
        const qFlagged = flaggedIds.includes(q.id)
        const isCurrent = idx === currentIdx

        let cls = 'border-slate-200 bg-white text-slate-700 hover:border-slate-300'
        if (config.mode === 'practice' && qAnswered) {
          cls =
            sel === q.correctIndex
              ? 'border-emerald-300 bg-emerald-50 text-emerald-800 font-semibold'
              : 'border-rose-300 bg-rose-50 text-rose-800 font-semibold'
        } else if (qAnswered) {
          cls = 'border-teal-300 bg-teal-50 text-teal-800 font-semibold'
        }

        return (
          <button
            key={q.id}
            type="button"
            onClick={() => {
              setCurrentIdx(idx)
              setShowNavMobile(false)
            }}
            aria-label={`Câu ${idx + 1}${qAnswered ? ', đã chọn' : ''}${qFlagged ? ', đã đánh dấu' : ''}`}
            className={`relative flex h-10 items-center justify-center rounded-lg border text-xs transition focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-teal-600 ${cls} ${
              isCurrent ? 'ring-2 ring-teal-600 ring-offset-1' : ''
            }`}
          >
            {idx + 1}
            {qFlagged && (
              <span
                className="absolute top-1 right-1 h-1.5 w-1.5 rounded-full bg-amber-500"
                aria-hidden="true"
              />
            )}
          </button>
        )
      })}
    </div>
  )

  return (
    <main className="mx-auto max-w-6xl px-4 py-5 sm:px-6 sm:py-7">
      {/* Top status bar */}
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center rounded-lg bg-slate-900 px-2.5 py-1 text-xs font-bold text-white">
            Câu {currentIdx + 1} / {total}
          </span>
          <span className="inline-flex items-center rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-600">
            Câu gốc #{currentQuestion.id}
          </span>
          <span className="hidden rounded-lg bg-teal-50 px-2.5 py-1 text-xs font-medium text-teal-800 sm:inline-flex">
            Chủ đề {currentQuestion.topicId}: {currentQuestion.topicTitle}
          </span>
        </div>

        <div className="flex items-center gap-2">
          {config.mode === 'practice' ? (
            <>
              <div className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-xs font-semibold text-emerald-800">
                <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                <span>
                  Đúng {practiceCorrect}/{answeredCount}
                </span>
              </div>
              {practiceStreak > 1 && (
                <div className="inline-flex items-center gap-1 rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1 text-xs font-semibold text-amber-800">
                  <Flame className="h-3.5 w-3.5 text-amber-600" aria-hidden="true" />
                  <span>{practiceStreak} liên tiếp</span>
                </div>
              )}
            </>
          ) : (
            <div
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1 text-xs font-bold tabular-nums ${timerColor}`}
            >
              <Clock className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Còn {formatDuration(remainingSeconds)}</span>
            </div>
          )}

          <button
            type="button"
            onClick={() => setShowNavMobile((v) => !v)}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 text-xs font-semibold text-slate-700 lg:hidden"
            aria-expanded={showNavMobile}
          >
            <Grid className="h-3.5 w-3.5" aria-hidden="true" />
            <span>
              {answeredCount}/{total}
            </span>
          </button>
        </div>
      </div>

      {/* Progress bar */}
      <div className="mb-5 h-2 w-full overflow-hidden rounded-full bg-slate-200">
        <div
          className="h-full rounded-full bg-teal-600 transition-all duration-200"
          style={{ width: `${progressPct}%` }}
        />
      </div>

      {showNavMobile && (
        <div className="mb-5 rounded-2xl border border-slate-200 bg-white p-4 shadow-xs lg:hidden">
          <div className="mb-3 flex items-center justify-between text-xs font-semibold text-slate-700">
            <span>Chọn nhanh câu hỏi</span>
            <span>
              Đã làm {answeredCount}/{total}
            </span>
          </div>
          {navigatorGrid}
        </div>
      )}

      <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
        {/* Main question card */}
        <section className="min-w-0 flex-1 rounded-2xl border border-slate-200 bg-white p-5 shadow-xs sm:p-7">
          <div className="mb-4 flex items-center justify-between gap-3">
            <span className="text-xs font-medium text-teal-700 sm:hidden">
              Chủ đề {currentQuestion.topicId}
            </span>
            <span className="hidden text-xs text-slate-400 sm:inline">
              Phím 1–4 / A–D chọn · Enter / → câu tiếp · F đánh dấu
            </span>

            <button
              type="button"
              onClick={() => onToggleFlag(currentQuestion.id)}
              aria-pressed={isFlagged}
              className={`inline-flex min-h-10 items-center gap-1.5 rounded-xl border px-3 text-xs font-semibold transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-amber-500 ${
                isFlagged
                  ? 'border-amber-300 bg-amber-50 text-amber-800'
                  : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              <Bookmark
                className={`h-4 w-4 ${isFlagged ? 'fill-amber-500 text-amber-600' : ''}`}
                aria-hidden="true"
              />
              <span>{isFlagged ? 'Đã đánh dấu' : 'Đánh dấu'}</span>
            </button>
          </div>

          <h2 className="text-lg leading-relaxed font-semibold text-slate-900 sm:text-xl">
            {currentQuestion.question}
          </h2>

          <div className="mt-6 space-y-3" role="radiogroup" aria-label="Các lựa chọn trả lời">
            {currentQuestion.options.map((optText, optIdx) => {
              const letter = OPTION_LETTERS[optIdx]
              const isSelected = selectedOption === optIdx
              const isCorrectOption = optIdx === currentQuestion.correctIndex

              let containerCls =
                'border-slate-200 bg-white text-slate-800 hover:border-teal-400 hover:bg-slate-50'
              let badgeCls = 'border-slate-200 bg-slate-100 text-slate-700'
              let statusBadge: React.ReactNode = null

              if (config.mode === 'practice' && isAnswered) {
                if (isCorrectOption) {
                  containerCls = 'border-emerald-500 bg-emerald-50/90 text-emerald-950 ring-1 ring-emerald-500'
                  badgeCls = 'border-emerald-600 bg-emerald-600 text-white'
                  statusBadge = (
                    <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-semibold text-emerald-800">
                      <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                      Đáp án đúng
                    </span>
                  )
                } else if (isSelected && !isCorrectOption) {
                  containerCls = 'border-rose-500 bg-rose-50/90 text-rose-950 ring-1 ring-rose-500'
                  badgeCls = 'border-rose-600 bg-rose-600 text-white'
                  statusBadge = (
                    <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-semibold text-rose-800">
                      <XCircle className="h-3.5 w-3.5" aria-hidden="true" />
                      Chưa đúng
                    </span>
                  )
                } else {
                  containerCls = 'border-slate-200 bg-slate-50/60 text-slate-500 opacity-75'
                }
              } else if (isSelected) {
                containerCls = 'border-teal-600 bg-teal-50/80 text-teal-950 ring-1 ring-teal-600'
                badgeCls = 'border-teal-700 bg-teal-700 text-white'
              }

              return (
                <button
                  key={`${currentQuestion.id}-${optIdx}`}
                  type="button"
                  role="radio"
                  aria-checked={isSelected}
                  disabled={isLocked}
                  onClick={() => onSelectAnswer(currentQuestion.id, optIdx)}
                  className={`flex min-h-14 w-full items-center justify-between gap-3 rounded-xl border p-3.5 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 disabled:cursor-default sm:p-4 ${containerCls}`}
                >
                  <div className="flex min-w-0 items-start gap-3">
                    <span
                      className={`mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border text-xs font-bold transition ${badgeCls}`}
                    >
                      {letter}
                    </span>
                    <span className="text-sm leading-relaxed font-medium sm:text-base">
                      {optText}
                    </span>
                  </div>
                  {statusBadge}
                </button>
              )
            })}
          </div>

          {/* Bottom nav */}
          <div className="mt-7 flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 pt-5">
            <button
              type="button"
              disabled={currentIdx === 0}
              onClick={goPrev}
              className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-4 text-sm font-semibold text-slate-700 transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-45"
            >
              <ChevronLeft className="h-4 w-4" aria-hidden="true" />
              <span>Câu trước</span>
            </button>

            <div className="flex items-center gap-2.5">
              {currentIdx < total - 1 && (
                <button
                  type="button"
                  onClick={goNext}
                  className="inline-flex min-h-11 items-center gap-1.5 rounded-xl bg-teal-700 px-5 text-sm font-semibold text-white shadow-xs transition hover:bg-teal-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-700"
                >
                  <span>Câu tiếp theo</span>
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </button>
              )}

              <button
                type="button"
                onClick={handleRequestSubmit}
                className={`inline-flex min-h-11 items-center gap-1.5 rounded-xl px-5 text-sm font-semibold transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-700 ${
                  currentIdx === total - 1
                    ? 'bg-teal-700 text-white shadow-xs hover:bg-teal-800'
                    : 'border border-slate-300 bg-white text-slate-800 hover:bg-slate-50'
                }`}
              >
                <Send className="h-4 w-4" aria-hidden="true" />
                <span>{config.mode === 'exam' ? 'Nộp bài' : 'Kết thúc & Tổng kết'}</span>
              </button>
            </div>
          </div>
        </section>

        {/* Desktop Question Navigator Sidebar */}
        <aside
          className="hidden w-72 shrink-0 rounded-2xl border border-slate-200 bg-white p-4 shadow-xs lg:block"
          aria-label="Danh sách câu hỏi"
        >
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-bold text-slate-900">Danh sách câu</h3>
            <span className="text-xs font-semibold text-teal-700">
              {answeredCount}/{total} đã chọn
            </span>
          </div>

          <div className="max-h-[60vh] overflow-y-auto pr-1">{navigatorGrid}</div>

          <div className="mt-4 flex flex-wrap gap-x-3 gap-y-1.5 border-t border-slate-100 pt-3 text-[11px] text-slate-500">
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-xs border border-slate-300 bg-white" />
              Chưa làm
            </span>
            {config.mode === 'practice' ? (
              <>
                <span className="inline-flex items-center gap-1">
                  <span className="h-2.5 w-2.5 rounded-xs bg-emerald-500" />
                  Đúng
                </span>
                <span className="inline-flex items-center gap-1">
                  <span className="h-2.5 w-2.5 rounded-xs bg-rose-500" />
                  Sai
                </span>
              </>
            ) : (
              <span className="inline-flex items-center gap-1">
                <span className="h-2.5 w-2.5 rounded-xs bg-teal-600" />
                Đã chọn
              </span>
            )}
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-amber-500" />
              Đánh dấu
            </span>
          </div>
        </aside>
      </div>

      {/* Confirm modal for unanswered exam questions */}
      {showSubmitConfirm && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="submit-dialog-title"
        >
          <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-6 shadow-xl">
            <h3 id="submit-dialog-title" className="text-lg font-bold text-slate-900">
              Xác nhận nộp bài?
            </h3>
            <p className="mt-2 text-sm text-slate-600">
              Bạn đã trả lời <strong>{answeredCount}/{total}</strong> câu. Hiện vẫn còn{' '}
              <strong className="text-rose-600">{unansweredCount} câu</strong> chưa chọn đáp án.
            </p>
            <div className="mt-5 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setShowSubmitConfirm(false)}
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50"
              >
                Làm tiếp
              </button>
              <button
                type="button"
                onClick={() => {
                  setShowSubmitConfirm(false)
                  onFinish()
                }}
                className="min-h-11 rounded-xl bg-teal-700 px-5 text-sm font-semibold text-white hover:bg-teal-800"
              >
                Vẫn nộp bài
              </button>
            </div>
          </div>
        </div>
      )}
    </main>
  )
}
