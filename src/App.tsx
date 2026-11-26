import { useCallback, useMemo, useState } from 'react'
import { Header } from './components/Header'
import { QuizRunner } from './components/QuizRunner'
import { ResultSummary } from './components/ResultSummary'
import { SetupScreen } from './components/SetupScreen'
import bankData from './data/questions.json'
import { buildSessionQuestions, calculateScore } from './lib/quizEngine'
import {
  clearProgress,
  loadProgress,
  recordCompletedAttempt,
  toggleFlaggedQuestion,
} from './lib/storage'
import type {
  PreparedQuestion,
  ProgressData,
  QuestionBank,
  QuizConfig,
  ScoreReport,
} from './types/quiz'

const bank = bankData as QuestionBank

type AppScreen = 'setup' | 'quiz' | 'result'

const DEFAULT_CONFIG: QuizConfig = {
  scope: 'all',
  topicId: 1,
  mode: 'practice',
  shuffleQuestions: false,
  shuffleOptions: false,
  examMinutes: 45,
}

export function App() {
  const [screen, setScreen] = useState<AppScreen>('setup')
  const [config, setConfig] = useState<QuizConfig>(DEFAULT_CONFIG)
  const [progress, setProgress] = useState<ProgressData>(() => loadProgress())
  const [sessionQuestions, setSessionQuestions] = useState<PreparedQuestion[]>([])
  const [customRetryIds, setCustomRetryIds] = useState<number[] | undefined>(undefined)
  const [answers, setAnswers] = useState<Record<number, number>>({})
  const [elapsedSeconds, setElapsedSeconds] = useState(0)
  const [lastReport, setLastReport] = useState<ScoreReport | null>(null)
  const [showExitConfirm, setShowExitConfirm] = useState(false)

  const getScopeLabel = useCallback(
    (cfg: QuizConfig): string => {
      switch (cfg.scope) {
        case 'all':
          return 'Tất cả 120 câu'
        case 'topic': {
          const topic = bank.topics.find((t) => t.id === cfg.topicId)
          return topic ? `Chủ đề ${topic.id}: ${topic.title}` : `Chủ đề ${cfg.topicId}`
        }
        case 'wrong':
          return 'Ôn câu làm sai'
        case 'flagged':
          return 'Câu đã đánh dấu'
      }
    },
    [],
  )

  const startSession = useCallback(
    (overrideConfig?: QuizConfig, customIds?: number[]) => {
      const activeConfig = overrideConfig ?? config
      const sourceQuestions = customIds
        ? bank.questions.filter((q) => customIds.includes(q.id))
        : bank.questions

      const prepared = buildSessionQuestions(
        sourceQuestions,
        customIds ? { ...activeConfig, scope: 'all' } : activeConfig,
        progress,
      )

      if (prepared.length === 0) return

      setConfig(activeConfig)
      setCustomRetryIds(customIds)
      setSessionQuestions(prepared)
      setAnswers({})
      setElapsedSeconds(0)
      setLastReport(null)
      setScreen('quiz')
    },
    [config, progress],
  )

  const handleSelectAnswer = useCallback((questionId: number, optionIndex: number) => {
    setAnswers((prev) => ({ ...prev, [questionId]: optionIndex }))
  }, [])

  const handleToggleFlag = useCallback((questionId: number) => {
    setProgress((prev) => toggleFlaggedQuestion(prev, questionId))
  }, [])

  const handleTickElapsed = useCallback(() => {
    setElapsedSeconds((sec) => sec + 1)
  }, [])

  const handleFinishQuiz = useCallback(() => {
    const report = calculateScore(sessionQuestions, answers)
    const answeredOnlyCorrect = report.correctIds
    const answeredWrongOrSkipped = sessionQuestions
      .filter((q) => answers[q.id] !== undefined && answers[q.id] !== q.correctIndex)
      .map((q) => q.id)

    const updated = recordCompletedAttempt(
      progress,
      answeredOnlyCorrect,
      answeredWrongOrSkipped,
      {
        id: `${Date.now()}`,
        timestamp: Date.now(),
        mode: config.mode,
        scopeLabel: getScopeLabel(config),
        total: report.total,
        correct: report.correct,
        scoreOutOf10: report.scoreOutOf10,
        elapsedSeconds,
      },
    )

    setProgress(updated)
    setLastReport(report)
    setScreen('result')
  }, [answers, config, elapsedSeconds, getScopeLabel, progress, sessionQuestions])

  const handleBackHome = useCallback(() => {
    if (screen === 'quiz' && Object.keys(answers).length > 0) {
      setShowExitConfirm(true)
      return
    }
    setScreen('setup')
  }, [answers, screen])

  const handleRetryWrong = useCallback(
    (wrongIds: number[]) => {
      startSession({ ...config, scope: 'wrong', mode: 'practice' }, wrongIds)
    },
    [config, startSession],
  )

  const handleResetProgress = useCallback(() => {
    setProgress(clearProgress())
    setConfig((prev) =>
      prev.scope === 'wrong' || prev.scope === 'flagged'
        ? { ...prev, scope: 'all' }
        : prev,
    )
  }, [])

  const computedReport = useMemo(() => {
    if (lastReport) return lastReport
    return calculateScore(sessionQuestions, answers)
  }, [answers, lastReport, sessionQuestions])

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      <Header
        courseTitle={bank.courseTitle}
        courseCode={bank.courseCode}
        progress={progress}
        inQuizOrResult={screen !== 'setup'}
        onBackHome={handleBackHome}
      />

      {screen === 'setup' && (
        <SetupScreen
          topics={bank.topics}
          questions={bank.questions}
          config={config}
          progress={progress}
          onChangeConfig={setConfig}
          onStart={(override) => startSession(override)}
          onResetProgress={handleResetProgress}
        />
      )}

      {screen === 'quiz' && (
        <QuizRunner
          questions={sessionQuestions}
          config={config}
          answers={answers}
          flaggedIds={progress.flaggedIds}
          elapsedSeconds={elapsedSeconds}
          onSelectAnswer={handleSelectAnswer}
          onToggleFlag={handleToggleFlag}
          onTickElapsed={handleTickElapsed}
          onFinish={handleFinishQuiz}
        />
      )}

      {screen === 'result' && (
        <ResultSummary
          questions={sessionQuestions}
          answers={answers}
          report={computedReport}
          mode={config.mode}
          flaggedIds={progress.flaggedIds}
          elapsedSeconds={elapsedSeconds}
          onToggleFlag={handleToggleFlag}
          onRetryWrong={handleRetryWrong}
          onRetrySame={() => startSession(config, customRetryIds)}
          onBackHome={() => setScreen('setup')}
        />
      )}

      {showExitConfirm && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="exit-dialog-title"
        >
          <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-6 shadow-xl">
            <h3 id="exit-dialog-title" className="text-lg font-bold text-slate-900">
              Thoát bài làm hiện tại?
            </h3>
            <p className="mt-2 text-sm text-slate-600">
              Lượt làm bài này chưa được chấm điểm tổng kết. Nếu quay về trang chủ, các đáp án bạn vừa chọn trong lượt này sẽ không lưu vào lịch sử.
            </p>
            <div className="mt-5 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setShowExitConfirm(false)}
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50"
              >
                Tiếp tục làm bài
              </button>
              <button
                type="button"
                onClick={() => {
                  setShowExitConfirm(false)
                  setScreen('setup')
                }}
                className="min-h-11 rounded-xl bg-rose-600 px-5 text-sm font-semibold text-white hover:bg-rose-700"
              >
                Về trang chủ
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

export default App
