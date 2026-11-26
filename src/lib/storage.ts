import type { AttemptSummary, ProgressData } from '../types/quiz'

const STORAGE_KEY = 'tttdqt_quiz_progress_v1'
const MAX_HISTORY_ITEMS = 12

const DEFAULT_PROGRESS: ProgressData = {
  wrongIds: [],
  flaggedIds: [],
  masteredIds: [],
  history: [],
}

function getStorage(): Storage | null {
  try {
    if (typeof window === 'undefined' || !window.localStorage) {
      return null
    }
    return window.localStorage
  } catch {
    return null
  }
}

export function loadProgress(): ProgressData {
  const storage = getStorage()
  if (!storage) return { ...DEFAULT_PROGRESS }
  try {
    const raw = storage.getItem(STORAGE_KEY)
    if (!raw) return { ...DEFAULT_PROGRESS }
    const parsed = JSON.parse(raw) as Partial<ProgressData>
    return {
      wrongIds: Array.isArray(parsed.wrongIds) ? parsed.wrongIds.filter(Number.isInteger) : [],
      flaggedIds: Array.isArray(parsed.flaggedIds) ? parsed.flaggedIds.filter(Number.isInteger) : [],
      masteredIds: Array.isArray(parsed.masteredIds) ? parsed.masteredIds.filter(Number.isInteger) : [],
      history: Array.isArray(parsed.history) ? parsed.history.slice(0, MAX_HISTORY_ITEMS) : [],
    }
  } catch {
    return { ...DEFAULT_PROGRESS }
  }
}

export function saveProgress(data: ProgressData): void {
  const storage = getStorage()
  if (!storage) return
  try {
    storage.setItem(STORAGE_KEY, JSON.stringify(data))
  } catch {
    // Ignore storage quota errors in restricted browsing contexts.
  }
}

export function toggleFlaggedQuestion(current: ProgressData, questionId: number): ProgressData {
  const exists = current.flaggedIds.includes(questionId)
  const flaggedIds = exists
    ? current.flaggedIds.filter((id) => id !== questionId)
    : [...current.flaggedIds, questionId].sort((a, b) => a - b)
  const next: ProgressData = { ...current, flaggedIds }
  saveProgress(next)
  return next
}

export function recordCompletedAttempt(
  current: ProgressData,
  correctIds: readonly number[],
  wrongIds: readonly number[],
  summary: AttemptSummary,
): ProgressData {
  const wrongSet = new Set(current.wrongIds)
  const masteredSet = new Set(current.masteredIds)

  for (const id of correctIds) {
    wrongSet.delete(id)
    masteredSet.add(id)
  }
  for (const id of wrongIds) {
    wrongSet.add(id)
    masteredSet.delete(id)
  }

  const next: ProgressData = {
    wrongIds: Array.from(wrongSet).sort((a, b) => a - b),
    flaggedIds: current.flaggedIds,
    masteredIds: Array.from(masteredSet).sort((a, b) => a - b),
    history: [summary, ...current.history].slice(0, MAX_HISTORY_ITEMS),
  }
  saveProgress(next)
  return next
}

export function clearProgress(): ProgressData {
  const next: ProgressData = {
    wrongIds: [],
    flaggedIds: [],
    masteredIds: [],
    history: [],
  }
  saveProgress(next)
  return next
}

