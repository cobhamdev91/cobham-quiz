import { AlertCircle, ArrowLeft, Bookmark, BookOpenCheck } from 'lucide-react'
import type { ProgressData } from '../types/quiz'

interface HeaderProps {
  courseTitle: string
  courseCode: string
  progress: ProgressData
  inQuizOrResult: boolean
  onBackHome: () => void
}

export function Header({
  courseTitle,
  courseCode,
  progress,
  inQuizOrResult,
  onBackHome,
}: HeaderProps) {
  return (
    <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">
      <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div className="flex min-w-0 items-center gap-3">
          {inQuizOrResult ? (
            <button
              type="button"
              onClick={onBackHome}
              aria-label="Về trang chủ"
              className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 text-sm font-medium text-slate-700 transition hover:bg-slate-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600"
            >
              <ArrowLeft className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span className="hidden sm:inline">Trang chủ</span>
            </button>
          ) : (
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-teal-700 text-white shadow-xs">
              <BookOpenCheck className="h-5 w-5" aria-hidden="true" />
            </div>
          )}

          <div className="min-w-0">
            <h1 className="truncate text-base font-bold text-slate-900 sm:text-lg">
              {courseTitle}
            </h1>
            <p className="truncate text-xs text-slate-500">
              Mã HP: {courseCode} · 120 câu trắc nghiệm
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <div
            className="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700"
            title="Số câu từng làm sai"
          >
            <AlertCircle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span>{progress.wrongIds.length}</span>
            <span className="hidden md:inline">câu sai</span>
          </div>

          <div
            className="inline-flex items-center gap-1.5 rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-xs font-medium text-amber-800"
            title="Số câu đã đánh dấu xem lại"
          >
            <Bookmark className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            <span>{progress.flaggedIds.length}</span>
            <span className="hidden md:inline">đánh dấu</span>
          </div>
        </div>
      </div>
    </header>
  )
}

