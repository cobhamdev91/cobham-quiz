import { useMemo, useState } from 'react'
import {
  Award,
  Bookmark,
  CheckCircle2,
  Home,
  RotateCcw,
  Target,
  XCircle,
} from 'lucide-react'
import { formatDuration, OPTION_LETTERS } from '../lib/quizEngine'
import type { PreparedQuestion, ScoreReport } from '../types/quiz'

interface ResultSummaryProps {
  questions: PreparedQuestion[]
  answers: Record<number, number>
  report: ScoreReport
  mode: 'practice' | 'exam'
  flaggedIds: number[]
  elapsedSeconds: number
  onToggleFlag: (questionId: number) => void
  onRetryWrong: (wrongIds: number[]) => void
  onRetrySame: () => void
  onBackHome: () => void
}

type ReviewFilter = 'all' | 'wrong' | 'correct' | 'flagged'

export function ResultSummary({
  questions,
  answers,
  report,
  mode,
  flaggedIds,
  elapsedSeconds,
  onToggleFlag,
  onRetryWrong,
  onRetrySame,
  onBackHome,
}: ResultSummaryProps) {
  const retryTargetIds = mode === 'exam' ? report.wrongIds : report.answeredWrongIds
  const [filter, setFilter] = useState<ReviewFilter>(
    report.answeredWrongIds.length > 0 ? 'wrong' : 'all',
  )

  const flaggedSet = useMemo(() => new Set(flaggedIds), [flaggedIds])

  const filteredQuestions = useMemo(() => {
    return questions.filter((q) => {
      const sel = answers[q.id]
      const isRight = sel === q.correctIndex
      switch (filter) {
        case 'all':
          return true
        case 'wrong':
          return !isRight
        case 'correct':
          return isRight
        case 'flagged':
          return flaggedSet.has(q.id)
      }
    })
  }, [answers, filter, flaggedSet, questions])

  return (
    <main className="mx-auto max-w-5xl px-4 py-6 sm:px-6 sm:py-8">
      {/* Score overview card */}
      <section className="rounded-2xl border border-slate-200 bg-white p-6 shadow-xs sm:p-8">
        <div className="flex flex-col justify-between gap-6 md:flex-row md:items-center">
          <div className="flex items-start gap-4">
            <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-teal-50 text-teal-700">
              <Award className="h-8 w-8" aria-hidden="true" />
            </div>
            <div>
              <p className="text-xs font-semibold tracking-wider text-teal-700 uppercase">
                Kết quả bài làm
              </p>
              <div className="mt-1 flex items-baseline gap-3">
                <span className="text-3xl font-bold text-slate-900 sm:text-4xl">
                  {report.scoreOutOf10} / 10
                </span>
                <span className="rounded-full bg-teal-100 px-3 py-0.5 text-sm font-semibold text-teal-800">
                  {report.percentage}% chính xác
                </span>
              </div>
              <p className="mt-1.5 text-sm text-slate-600">
                Đúng <strong>{report.correct}</strong>/{report.total} câu · Sai/bỏ trống{' '}
                <strong>{report.wrong}</strong> câu · Thời gian:{' '}
                <strong>{formatDuration(elapsedSeconds)}</strong>
              </p>
            </div>
          </div>

          <div className="flex flex-wrap gap-2.5">
            {retryTargetIds.length > 0 && (
              <button
                type="button"
                onClick={() => onRetryWrong(retryTargetIds)}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-rose-600 px-4 text-sm font-semibold text-white shadow-xs transition hover:bg-rose-700"
              >
                <Target className="h-4 w-4" aria-hidden="true" />
                <span>Ôn lại {retryTargetIds.length} câu chưa đúng</span>
              </button>
            )}

            <button
              type="button"
              onClick={onRetrySame}
              className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-teal-700 px-4 text-sm font-semibold text-white shadow-xs transition hover:bg-teal-800"
            >
              <RotateCcw className="h-4 w-4" aria-hidden="true" />
              <span>Làm lại bộ này</span>
            </button>

            <button
              type="button"
              onClick={onBackHome}
              className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-slate-200 bg-white px-4 text-sm font-semibold text-slate-700 transition hover:bg-slate-50"
            >
              <Home className="h-4 w-4" aria-hidden="true" />
              <span>Trang chủ</span>
            </button>
          </div>
        </div>

        {/* Topic breakdown */}
        <div className="mt-7 border-t border-slate-100 pt-6">
          <h3 className="text-sm font-bold text-slate-900">Chi tiết theo chủ đề</h3>
          <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {report.byTopic.map((tb) => {
              const pct = tb.total === 0 ? 0 : Math.round((tb.correct / tb.total) * 100)
              return (
                <div
                  key={tb.topicId}
                  className="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5"
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="truncate font-semibold text-slate-800">
                      Chủ đề {tb.topicId}: {tb.topicTitle}
                    </span>
                    <span className="shrink-0 font-bold text-teal-700">
                      {tb.correct}/{tb.total} ({pct}%)
                    </span>
                  </div>
                  <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
                    <div
                      className="h-full rounded-full bg-teal-600"
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      </section>

      {/* Detailed question review */}
      <section className="mt-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="text-base font-bold text-slate-900">Xem lại đáp án chi tiết</h3>
          <div className="flex flex-wrap gap-2">
            {(
              [
                ['all', `Tất cả (${questions.length})`],
                ['wrong', `Câu sai (${report.wrong})`],
                ['correct', `Câu đúng (${report.correct})`],
                ['flagged', `Đánh dấu (${questions.filter((q) => flaggedSet.has(q.id)).length})`],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                onClick={() => setFilter(key)}
                className={`min-h-9 rounded-lg border px-3 text-xs font-semibold transition ${
                  filter === key
                    ? 'border-teal-600 bg-teal-700 text-white'
                    : 'border-slate-200 bg-white text-slate-700 hover:bg-slate-50'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {filteredQuestions.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center text-sm text-slate-500">
            Không có câu hỏi nào thuộc bộ lọc này.
          </div>
        ) : (
          <div className="space-y-4">
            {filteredQuestions.map((q) => {
              const selected = answers[q.id]
              const isCorrect = selected === q.correctIndex
              const isFlagged = flaggedSet.has(q.id)

              return (
                <article
                  key={q.id}
                  className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs"
                >
                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded-md bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-700">
                        Câu #{q.id}
                      </span>
                      <span className="text-xs text-slate-500">Chủ đề {q.topicId}</span>
                      {isCorrect ? (
                        <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2.5 py-0.5 text-xs font-semibold text-emerald-800">
                          <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                          Đúng
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-semibold text-rose-800">
                          <XCircle className="h-3.5 w-3.5" aria-hidden="true" />
                          {selected === undefined ? 'Bỏ trống' : 'Sai'}
                        </span>
                      )}
                    </div>

                    <button
                      type="button"
                      onClick={() => onToggleFlag(q.id)}
                      className={`inline-flex min-h-8 items-center gap-1 rounded-lg border px-2.5 text-xs font-medium transition ${
                        isFlagged
                          ? 'border-amber-300 bg-amber-50 text-amber-800'
                          : 'border-slate-200 bg-white text-slate-500 hover:bg-slate-50'
                      }`}
                    >
                      <Bookmark
                        className={`h-3.5 w-3.5 ${isFlagged ? 'fill-amber-500 text-amber-600' : ''}`}
                        aria-hidden="true"
                      />
                      <span>{isFlagged ? 'Đã đánh dấu' : 'Đánh dấu'}</span>
                    </button>
                  </div>

                  <h4 className="font-semibold text-slate-900">{q.question}</h4>

                  <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {q.options.map((opt, idx) => {
                      const isRightOpt = idx === q.correctIndex
                      const isPickedWrong = selected === idx && !isRightOpt

                      let cls = 'border-slate-200 bg-slate-50/50 text-slate-700'
                      if (isRightOpt) {
                        cls = 'border-emerald-400 bg-emerald-50 text-emerald-950 font-medium'
                      } else if (isPickedWrong) {
                        cls = 'border-rose-400 bg-rose-50 text-rose-950'
                      }

                      return (
                        <div
                          key={idx}
                          className={`flex items-start justify-between gap-2 rounded-xl border px-3 py-2.5 text-sm ${cls}`}
                        >
                          <span>
                            <strong className="mr-1.5">{OPTION_LETTERS[idx]}.</strong>
                            {opt}
                          </span>
                          {isRightOpt && (
                            <CheckCircle2
                              className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600"
                              aria-label="Đáp án đúng"
                            />
                          )}
                          {isPickedWrong && (
                            <XCircle
                              className="mt-0.5 h-4 w-4 shrink-0 text-rose-600"
                              aria-label="Bạn đã chọn"
                            />
                          )}
                        </div>
                      )
                    })}
                  </div>
                </article>
              )
            })}
          </div>
        )}
      </section>
    </main>
  )
}
