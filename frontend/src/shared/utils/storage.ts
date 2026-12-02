/**
 * Supported browser Web Storage targets.
 */
export type StorageArea = 'session' | 'local'

function resolveStorage(area: StorageArea): Storage | null {
  try {
    if (area === 'local') {
      return typeof localStorage !== 'undefined' ? localStorage : null
    }
    return typeof sessionStorage !== 'undefined' ? sessionStorage : null
  } catch {
    return null
  }
}

/**
 * Safely reads a UTF-8 string value from sessionStorage or localStorage.
 */
export function readStorage(key: string, area: StorageArea = 'session'): string | null {
  const storage = resolveStorage(area)
  if (!storage) {
    return null
  }
  try {
    return storage.getItem(key)
  } catch {
    return null
  }
}

/**
 * Safely writes or removes a string key in sessionStorage or localStorage.
 */
export function writeStorage(key: string, value: string | null, area: StorageArea = 'session'): void {
  const storage = resolveStorage(area)
  if (!storage) {
    return
  }
  try {
    if (value === null) {
      storage.removeItem(key)
    } else {
      storage.setItem(key, value)
    }
  } catch {
    // Storage unavailable in restricted browser contexts; fail silently without crashing flows.
  }
}

/**
 * Safely reads and parses a typed JSON object map from Web Storage.
 */
export function readJsonStorage<T>(key: string, fallback: T, area: StorageArea = 'session'): T {
  const raw = readStorage(key, area)
  if (!raw) {
    return fallback
  }
  try {
    const parsed = JSON.parse(raw) as unknown
    if (parsed !== null && typeof parsed === 'object') {
      return parsed as T
    }
  } catch {
    // Ignore malformed persisted payloads safely.
  }
  return fallback
}

/**
 * Safely serializes and stores a JSON payload in Web Storage.
 */
export function writeJsonStorage(key: string, value: unknown, area: StorageArea = 'session'): void {
  try {
    writeStorage(key, JSON.stringify(value), area)
  } catch {
    // Ignore serialization failures safely.
  }
}

