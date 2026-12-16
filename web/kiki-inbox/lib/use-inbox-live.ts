'use client'

import { useEffect, useRef } from 'react'

/** Subscribe to gateway SSE invalidate events and refresh inbox data. */
export function useInboxLive(onInvalidate: () => void, enabled = true) {
  const cb = useRef(onInvalidate)
  cb.current = onInvalidate

  useEffect(() => {
    if (!enabled || typeof window === 'undefined') return
    let es: EventSource | null = null
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let closed = false

    const connect = () => {
      if (closed) return
      es = new EventSource('/dashboard/api/events', { withCredentials: true })
      es.onmessage = () => {
        cb.current()
      }
      es.addEventListener('hello', () => {
        // connected
      })
      es.onerror = () => {
        es?.close()
        es = null
        if (!closed) retryTimer = setTimeout(connect, 4000)
      }
    }

    connect()
    return () => {
      closed = true
      if (retryTimer) clearTimeout(retryTimer)
      es?.close()
    }
  }, [enabled])
}
