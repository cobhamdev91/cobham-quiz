import type { Ref } from 'vue'
import { formatErrorMessage } from '@/shared/api/client'

/**
 * Shared loading and feedback reactive refs controlled by store async actions.
 */
export interface AsyncStateRefs {
  loading: Ref<boolean>
  errorMessage: Ref<string | null>
  successMessage?: Ref<string | null>
}

/**
 * Executes an async store action with automatic loading flag and localized error capture, rethrowing on failure.
 */
export async function runAsync<T>(state: AsyncStateRefs, action: () => Promise<T>): Promise<T> {
  state.loading.value = true
  state.errorMessage.value = null
  if (state.successMessage) {
    state.successMessage.value = null
  }
  try {
    return await action()
  } catch (err) {
    state.errorMessage.value = formatErrorMessage(err)
    throw err
  } finally {
    state.loading.value = false
  }
}

/**
 * Executes an async store action with automatic loading flag and localized error capture, returning boolean success.
 */
export async function runSafe(state: AsyncStateRefs, action: () => Promise<unknown>): Promise<boolean> {
  try {
    await runAsync(state, action)
    return true
  } catch {
    return false
  }
}

