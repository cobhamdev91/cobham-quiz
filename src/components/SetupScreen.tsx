import { useState } from 'react'
import {
  AlertCircle,
  Bookmark,
  CheckCircle2,
  Clock,
  History,
  Layers,
  Play,
  RotateCcw,
  Shuffle,
  Sparkles,
  Trash2,
} from 'lucide-react'
import { formatDuration } from '../lib/quizEngine'
import type { ProgressData, Question, QuizConfig, QuizMode, QuizScope, Topic } from '../types/quiz'

interface SetupScreenProps {
  topics: Topic[]
  questions: Question[]
  config: QuizConfig
  progress: ProgressData
  onChangeConfig: (next: QuizConfig) => void
  onStart: (overrideConfig?: QuizConfig) => void
  onResetProgress: () => void
}

const EXAM_MINUTE_PRESETS = [15, 30, 45, 60] as const

export function SetupScreen({
  topics,
  questions,
  config,
  progress,
  onChangeConfig,
  onStart,
  onResetProgress,
}: SetupScreenProps) {
  const [confirmReset, setConfirmReset] = useState(false)

  const masteredSet = new Set(progress.masteredIds)

  const getScopeCount = (scope: QuizScope, topicId = config.topicId): number => {
    switch (scope) {
      case 'all':
        return questions.length
      case 'topic':
        return questions.filter((q) => q.topicId === topicId).length
      case 'wrong':
        return progress.wrongIds.length
      case 'flagged':
        return progress.flaggedIds.length
    }
  }

  const selectedCount = getScopeCount(config.scope, config.topicId)

  const setScope = (scope: QuizScope, topicId = config.topicId) => {
    onChangeConfig({ ...config, scope, topicId })
  }

  const setMode = (mode: QuizMode) => {
    onChangeConfig({ ...config, mode })
  }

  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 sm:py-8">
      <div className="mb-6 rounded-2xl border border-teal-200 bg-gradient-to-r from-teal-700 to-emerald-700 p-5 text-white shadow-sm sm:p-6">
        <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
          <div>
            <p className="text-xs font-semibold tracking-wider text-teal-100 uppercase">
              Ôn tập cá nhân · Không cần đăng nhập
            </p>
            <h2 className="mt-1 text-xl font-bold sm:text-2xl">
              Ngân hàng 120 câu trắc nghiệm TTTDQT trong Du lịch
            </h2>
            <p className="mt-1 text-sm text-teal-50">
              Chọn phạm vi theo chủ đề hoặc làm thử toàn bộ đề; tiến độ và câu làm sai tự động lưu trên trình duyệt.
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-3 rounded-xl bg-white/15 px-4 py-3 backdrop-blur-xs">
            <CheckCircle2 className="h-6 w-6 shrink-0 text-emerald-200" aria-hidden="true" />
            <div>
              <div className="text-xs text-teal-100">Đã nắm vững</div>
              <div className="text-lg font-bold">
                {progress.masteredIds.length} / {questions.length} câu
              </div>
            </div>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left: Scope selection */}
        <section className="space-y-4 lg:col-span-7" aria-labelledby="scope-heading">
          <div className="flex items-center justify-between">
            <h3 id="scope-heading" className="text-base font-bold text-slate-900">
              1. Chọn bộ câu hỏi
            </h3>
            <span className="text-xs text-slate-500">5 chủ đề · 24 câu/chủ đề</span>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <button
              type="button"
              onClick={() => setScope('all')}
              className={`flex min-h-24 flex-col justify-between rounded-2xl border p-4 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 ${
                config.scope === 'all'
                  ? 'border-teal-600 bg-teal-50/70 ring-1 ring-teal-600'
                  : 'border-slate-200 bg-white hover:border-slate-300'
              }`}
            >
              <div className="flex items-center justify-between">
                <Layers className="h-5 w-5 text-teal-700" aria-hidden="true" />
                <span className="rounded-full bg-slate-100 px-2 py-0.5 text-xs font-semibold text-slate-700">
                  {questions.length} câu
                </span>
              </div>
              <div className="mt-3">
                <div className="font-semibold text-slate-900">Tất cả 120 câu</div>
                <div className="text-xs text-slate-500">Toàn bộ ngân hàng đề</div>
              </div>
            </button>

            <button
              type="button"
              disabled={progress.wrongIds.length === 0}
              onClick={() => setScope('wrong')}
              className={`flex min-h-24 flex-col justify-between rounded-2xl border p-4 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 disabled:cursor-not-allowed disabled:opacity-55 ${
                config.scope === 'wrong'
                  ? 'border-rose-500 bg-rose-50/70 ring-1 ring-rose-500'
                  : 'border-slate-200 bg-white hover:border-slate-300'
              }`}
            >
              <div className="flex items-center justify-between">
                <AlertCircle className="h-5 w-5 text-rose-600" aria-hidden="true" />
                <span className="rounded-full bg-rose-100 px-2 py-0.5 text-xs font-semibold text-rose-700">
                  {progress.wrongIds.length} câu
                </span>
              </div>
              <div className="mt-3">
                <div className="font-semibold text-slate-900">Ôn câu làm sai</div>
                <div className="text-xs text-slate-500">
                  {progress.wrongIds.length === 0 ? 'Chưa có câu sai' : 'Luyện lại các câu hay nhầm'}
                </div>
              </div>
            </button>

            <button
              type="button"
              disabled={progress.flaggedIds.length === 0}
              onClick={() => setScope('flagged')}
              className={`flex min-h-24 flex-col justify-between rounded-2xl border p-4 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 disabled:cursor-not-allowed disabled:opacity-55 ${
                config.scope === 'flagged'
                  ? 'border-amber-500 bg-amber-50/70 ring-1 ring-amber-500'
                  : 'border-slate-200 bg-white hover:border-slate-300'
              }`}
            >
              <div className="flex items-center justify-between">
                <Bookmark className="h-5 w-5 text-amber-600" aria-hidden="true" />
                <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-semibold text-amber-800">
                  {progress.flaggedIds.length} câu
                </span>
              </div>
              <div className="mt-3">
                <div className="font-semibold text-slate-900">Câu đánh dấu</div>
                <div className="text-xs text-slate-500">
                  {progress.flaggedIds.length === 0 ? 'Chưa đánh dấu câu nào' : 'Xem lại câu đã lưu'}
                </div>
              </div>
            </button>
          </div>

          <div className="space-y-2.5">
            <div className="text-sm font-semibold text-slate-700">Hoặc chọn theo từng chủ đề</div>
            {topics.map((topic) => {
              const topicQs = questions.filter((q) => q.topicId === topic.id)
              const topicMastered = topicQs.filter((q) => masteredSet.has(q.id)).length
              const pct = Math.round((topicMastered / topicQs.length) * 100)
              const isSelected = config.scope === 'topic' && config.topicId === topic.id

              return (
                <button
                  key={topic.id}
                  type="button"
                  onClick={() => setScope('topic', topic.id)}
                  className={`w-full rounded-2xl border p-4 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 ${
                    isSelected
                      ? 'border-teal-600 bg-teal-50/70 ring-1 ring-teal-600'
                      : 'border-slate-200 bg-white hover:border-slate-300'
                  }`}
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="inline-flex rounded-md bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-700">
                          Chủ đề {topic.id}
                        </span>
                        <span className="text-xs text-slate-500">{topicQs.length} câu</span>
                      </div>
                      <div className="mt-1.5 font-semibold text-slate-900">{topic.title}</div>
                      <p className="mt-1 line-clamp-2 text-xs text-slate-600">{topic.description}</p>
                    </div>
                    <div className="shrink-0 text-right">
                      <div className="text-xs font-semibold text-teal-700">
                        {topicMastered}/{topicQs.length}
                      </div>
                      <div className="text-[11px] text-slate-400">đã đúng</div>
                    </div>
                  </div>
                  <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-slate-100">
                    <div
                      className="h-full rounded-full bg-teal-600 transition-all"
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </button>
              )
            })}
          </div>
        </section>

        {/* Right: Mode, options, start, history */}
        <aside className="space-y-4 lg:col-span-5" aria-labelledby="config-heading">
          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
            <h3 id="config-heading" className="text-base font-bold text-slate-900">
              2. Chế độ & Tùy chọn
            </h3>

            <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <button
                type="button"
                onClick={() => setMode('practice')}
                className={`flex min-h-20 flex-col justify-between rounded-xl border p-3.5 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 ${
                  config.mode === 'practice'
                    ? 'border-teal-600 bg-teal-50/70 ring-1 ring-teal-600'
                    : 'border-slate-200 bg-white hover:border-slate-300'
                }`}
              >
                <div className="flex items-center gap-2 font-semibold text-slate-900">
                  <Sparkles className="h-4 w-4 text-teal-700" aria-hidden="true" />
                  <span>Ôn tập</span>
                </div>
                <p className="mt-1 text-xs text-slate-600">
                  Chọn đáp án là biết đúng/sai và xem đáp án đúng ngay.
                </p>
              </button>

              <button
                type="button"
                onClick={() => setMode('exam')}
                className={`flex min-h-20 flex-col justify-between rounded-xl border p-3.5 text-left transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 ${
                  config.mode === 'exam'
                    ? 'border-teal-600 bg-teal-50/70 ring-1 ring-teal-600'
                    : 'border-slate-200 bg-white hover:border-slate-300'
                }`}
              >
                <div className="flex items-center gap-2 font-semibold text-slate-900">
                  <Clock className="h-4 w-4 text-teal-700" aria-hidden="true" />
                  <span>Thi thử</span>
                </div>
                <p className="mt-1 text-xs text-slate-600">
                  Có đồng hồ đếm ngược, nộp bài mới chấm điểm tổng kết.
                </p>
              </button>
            </div>

            {config.mode === 'exam' && (
              <div className="mt-4 rounded-xl border border-slate-200 bg-slate-50 p-3.5">
                <div className="text-xs font-semibold text-slate-700">
                  Thời gian làm bài (phút)
                </div>
                <div className="mt-2 flex flex-wrap gap-2">
                  {EXAM_MINUTE_PRESETS.map((mins) => (
                    <button
                      key={mins}
                      type="button"
                      onClick={() => onChangeConfig({ ...config, examMinutes: mins })}
                      className={`min-h-9 rounded-lg border px-3 text-xs font-semibold transition ${
                        config.examMinutes === mins
                          ? 'border-teal-600 bg-teal-700 text-white'
                          : 'border-slate-200 bg-white text-slate-700 hover:bg-slate-100'
                      }`}
                    >
                      {mins} phút
                    </button>
                  ))}
                </div>
              </div>
            )}

            <div className="mt-4 space-y-2.5 border-t border-slate-100 pt-4">
              <label className="flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-xl px-2 hover:bg-slate-50">
                <span className="flex items-center gap-2.5 text-sm font-medium text-slate-800">
                  <Shuffle className="h-4 w-4 text-slate-500" aria-hidden="true" />
                  Đảo thứ tự câu hỏi
                </span>
                <input
                  type="checkbox"
                  checked={config.shuffleQuestions}
                  onChange={(e) =>
                    onChangeConfig({ ...config, shuffleQuestions: e.target.checked })
                  }
                  className="h-4 w-4 rounded border-slate-300 text-teal-700 focus:ring-teal-600"
                />
              </label>

              <label className="flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-xl px-2 hover:bg-slate-50">
                <span className="flex items-center gap-2.5 text-sm font-medium text-slate-800">
                  <RotateCcw className="h-4 w-4 text-slate-500" aria-hidden="true" />
                  Đảo 4 đáp án A/B/C/D
                </span>
                <input
                  type="checkbox"
                  checked={config.shuffleOptions}
                  onChange={(e) =>
                    onChangeConfig({ ...config, shuffleOptions: e.target.checked })
                  }
                  className="h-4 w-4 rounded border-slate-300 text-teal-700 focus:ring-teal-600"
                />
              </label>
            </div>

            <button
              type="button"
              disabled={selectedCount === 0}
              onClick={() => onStart()}
              className="mt-5 inline-flex min-h-12 w-full items-center justify-center gap-2 rounded-xl bg-teal-700 px-5 text-base font-semibold text-white shadow-xs transition hover:bg-teal-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-700 disabled:cursor-not-allowed disabled:bg-slate-300"
            >
              <Play className="h-5 w-5" aria-hidden="true" />
              <span>Bắt đầu làm bài ({selectedCount} câu)</span>
            </button>
          </div>

          {/* History & Reset */}
          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                <History className="h-4 w-4 text-slate-500" aria-hidden="true" />
                <span>Lịch sử gần đây</span>
              </div>

              {(progress.history.length > 0 ||
                progress.masteredIds.length > 0 ||
                progress.wrongIds.length > 0 ||
                progress.flaggedIds.length > 0) && (
                <div>
                  {!confirmReset ? (
                    <button
                      type="button"
                      onClick={() => setConfirmReset(true)}
                      className="inline-flex min-h-9 items-center gap-1 rounded-lg px-2.5 text-xs font-medium text-slate-500 hover:bg-slate-100 hover:text-rose-600"
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>Xóa tiến độ</span>
                    </button>
                  ) : (
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => {
                          onResetProgress()
                          setConfirmReset(false)
                        }}
                        className="min-h-8 rounded-lg bg-rose-600 px-2.5 text-xs font-semibold text-white hover:bg-rose-700"
                      >
                        Xác nhận xóa
                      </button>
                      <button
                        type="button"
                        onClick={() => setConfirmReset(false)}
                        className="min-h-8 rounded-lg border border-slate-200 px-2.5 text-xs font-medium text-slate-600 hover:bg-slate-50"
                      >
                        Hủy
                      </button>
                    </div>
                  )}
                </div>
              )}
            </div>

            {progress.history.length === 0 ? (
              <p className="mt-3 text-xs text-slate-500">
                Chưa có lượt làm bài nào. Kết quả của bạn sẽ hiển thị tại đây.
              </p>
            ) : (
              <ul className="mt-3 divide-y divide-slate-100">
                {progress.history.slice(0, 5).map((item) => (
                  <li key={item.id} className="flex items-center justify-between gap-3 py-2.5 text-xs">
                    <div className="min-w-0">
                      <div className="truncate font-medium text-slate-800">{item.scopeLabel}</div>
                      <div className="text-slate-500">
                        {item.mode === 'exam' ? 'Thi thử' : 'Ôn tập'} ·{' '}
                        {formatDuration(item.elapsedSeconds)} ·{' '}
                        {new Date(item.timestamp).toLocaleTimeString('vi-VN', {
                          hour: '2-digit',
                          minute: '2-digit',
                        })}
                      </div>
                    </div>
                    <div className="shrink-0 text-right">
                      <div className="font-bold text-teal-700">{item.scoreOutOf10} đ</div>
                      <div className="text-slate-500">
                        {item.correct}/{item.total}
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </aside>
      </div>
    </main>
  )
}
