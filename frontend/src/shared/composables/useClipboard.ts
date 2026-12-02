import { onBeforeUnmount, ref, type Ref } from 'vue'

/**
 * Copies text reliably via Clipboard API on HTTPS/localhost and falls back to execCommand on HTTP LAN origins.
 */
export function useClipboard(resetDelayMs = 2000): {
  copiedKey: Ref<string | null>
  copyText: (text: string, key?: string) => Promise<boolean>
} {
  const copiedKey = ref<string | null>(null)
  let resetTimer: ReturnType<typeof setTimeout> | null = null

  function scheduleReset(): void {
    if (resetTimer !== null) {
      clearTimeout(resetTimer)
    }
    resetTimer = setTimeout(() => {
      copiedKey.value = null
      resetTimer = null
    }, resetDelayMs)
  }

  function legacyCopyFallback(text: string): boolean {
    if (typeof document === 'undefined' || typeof document.execCommand !== 'function') {
      return false
    }
    const textarea = document.createElement('textarea')
    textarea.value = text
    textarea.readOnly = true
    textarea.style.position = 'fixed'
    textarea.style.left = '-9999px'
    textarea.style.top = '0'
    document.body.appendChild(textarea)
    textarea.focus()
    textarea.select()
    try {
      return document.execCommand('copy')
    } catch {
      return false
    } finally {
      textarea.remove()
    }
  }

  async function tryWriteText(text: string): Promise<boolean> {
    if (typeof navigator !== 'undefined' && navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      try {
        await navigator.clipboard.writeText(text)
        return true
      } catch {
        return legacyCopyFallback(text)
      }
    }
    return legacyCopyFallback(text)
  }

  async function copyText(text: string, key = 'default'): Promise<boolean> {
    if (!text) {
      return false
    }
    const copied = await tryWriteText(text)
    if (copied) {
      copiedKey.value = key
      scheduleReset()
    }
    return copied
  }

  onBeforeUnmount(() => {
    if (resetTimer !== null) {
      clearTimeout(resetTimer)
      resetTimer = null
    }
  })

  return {
    copiedKey,
    copyText,
  }
}
