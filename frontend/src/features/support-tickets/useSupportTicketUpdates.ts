import { onBeforeUnmount, onMounted } from 'vue'
import { ADMIN_UI_REQUEST_HEADER } from '@/api/adminUIRequest'
import { buildApiUrl } from '@/api/url'
import type { SupportTicketRole } from '@/api/supportTickets'

const FALLBACK_MS = 30_000

// The stream only signals a change. Reload through the ordinary authenticated API.
export function useSupportTicketUpdates(role: SupportTicketRole, refresh: () => void) {
  let connection: AbortController | undefined
  let retry: ReturnType<typeof setTimeout> | undefined
  let fallback: ReturnType<typeof setInterval> | undefined
  const visible = () => document.visibilityState === 'visible'
  const refreshIfVisible = () => {
    if (visible()) refresh()
  }

  async function connect() {
    const token = localStorage.getItem('auth_token')
    if (!token || !visible() || connection) return
    const current = new AbortController()
    connection = current
    let delay = 5_000
    try {
      const admin = role === 'admin'
      const response = await fetch(buildApiUrl(`${admin ? '/admin' : ''}/support-tickets/events`), {
        headers: {
          Accept: 'text/event-stream',
          Authorization: `Bearer ${token}`,
          ...(admin ? { [ADMIN_UI_REQUEST_HEADER]: '1' } : {}),
        },
        cache: 'no-store',
        redirect: 'error',
        signal: current.signal,
      })
      if (!response.ok || !response.body || !response.headers.get('content-type')?.startsWith('text/event-stream')) {
        await response.body?.cancel()
        return
      }
      delay = 1_000
      const reader = response.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''
      try {
        while (!current.signal.aborted) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true })
          const frames = buffer.split(/\r?\n\r?\n/)
          buffer = frames.pop() ?? ''
          if (buffer.length > 1024) break
          if (frames.some((frame) => frame === 'data: refresh')) refreshIfVisible()
        }
      } finally {
        await reader.cancel().catch(() => {})
        reader.releaseLock()
      }
    } catch {
      // The periodic refresh still works during proxy or network interruptions.
    } finally {
      if (connection === current) {
        connection = undefined
        if (visible()) retry = setTimeout(connect, delay)
      }
    }
  }

  function stop() {
    clearTimeout(retry)
    connection?.abort()
    connection = undefined
  }

  function onVisibilityChange() {
    stop()
    if (visible()) {
      refresh()
      void connect()
    }
  }

  onMounted(() => {
    void connect()
    fallback = setInterval(refreshIfVisible, FALLBACK_MS)
    document.addEventListener('visibilitychange', onVisibilityChange)
  })
  onBeforeUnmount(() => {
    stop()
    clearInterval(fallback)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })
}
