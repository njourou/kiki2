'use client'

import { FormEvent, useEffect, useRef, useState } from 'react'
import useSWR from 'swr'
import { ArrowLeft, ArrowUpRight, Check, LoaderCircle, Sparkles, Trash2 } from 'lucide-react'
import type { ThreadResponse } from './conversation-thread'

type HermesMsg = {
  id?: string | number
  role?: string
  content?: string
  timestamp?: number
  tool_name?: string | null
  display_kind?: string | null
}

type SessionPayload = {
  user?: { name?: string; phone?: string; session_id?: string; workspace_id?: string }
  hermes_url?: string
  session?: { session?: { title?: string; model?: string; message_count?: number; last_active?: number } }
  messages?: { data?: HermesMsg[] }
}

type PendingWA = {
  id: string
  body: string
  preview?: string
  created_at?: string
}

type PendingPayload = {
  pending?: PendingWA[]
  count?: number
}

async function fetcher<T>(url: string): Promise<T> {
  const response = await fetch(url, { credentials: 'same-origin' })
  if (!response.ok) throw new Error('Unable to load Hermes session')
  return response.json()
}

function formatAt(ts?: number) {
  if (!ts) return ''
  const d = new Date(ts > 1e12 ? ts : ts * 1000)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleString()
}

export function KikiConversation({
  name,
  phone,
  data,
  onBack,
}: {
  name: string
  phone: string
  data?: ThreadResponse
  onBack: () => void
}) {
  const latestInbound = [...(data?.messages ?? [])].reverse().find(message => message.direction !== 'out' && message.body)
  const { data: session, error, isLoading, isValidating, mutate } = useSWR<SessionPayload>(
    phone ? `/dashboard/api/session?phone=${encodeURIComponent(phone)}&limit=120` : null,
    fetcher,
    { refreshInterval: 12000, shouldRetryOnError: false },
  )
  const { data: pendingData, mutate: mutatePending } = useSWR<PendingPayload>(
    phone ? `/dashboard/api/session/wa-pending?phone=${encodeURIComponent(phone)}` : null,
    fetcher,
    { refreshInterval: 8000, shouldRetryOnError: false },
  )
  const [draft, setDraft] = useState('')
  const [sending, setSending] = useState(false)
  const [sendError, setSendError] = useState('')
  const [actingId, setActingId] = useState('')
  const [edits, setEdits] = useState<Record<string, string>>({})
  const scroller = useRef<HTMLDivElement>(null)
  const messages = session?.messages?.data ?? []
  const sessionId = session?.user?.session_id || ''
  const hermesUrl = session?.hermes_url || (sessionId ? `https://hermes.getkiki.co.ke/chat?resume=${encodeURIComponent(sessionId)}` : 'https://hermes.getkiki.co.ke/')
  const meta = session?.session?.session
  const pending = pendingData?.pending ?? []

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    el.scrollTop = el.scrollHeight
  }, [messages.length, sending, pending.length])

  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    const input = draft.trim()
    if (!input || sending) return
    setSending(true)
    setSendError('')
    try {
      const response = await fetch('/dashboard/api/session/chat', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ phone, input }),
      })
      if (!response.ok) {
        const text = await response.text()
        throw new Error(text || 'Send failed')
      }
      const payload = await response.json().catch(() => null) as { ops?: { pending?: PendingWA[] } } | null
      if (payload?.ops?.pending) {
        await mutatePending({ pending: payload.ops.pending, count: payload.ops.pending.length }, false)
      } else {
        await mutatePending()
      }
      setDraft('')
      await mutate()
    } catch (err) {
      setSendError(err instanceof Error ? err.message : 'Send failed')
    } finally {
      setSending(false)
    }
  }

  async function approveDraft(id: string, all = false) {
    const key = all ? 'all' : id
    setActingId(key)
    setSendError('')
    try {
      const body: Record<string, unknown> = { phone, all }
      if (!all) {
        body.id = id
        const edited = edits[id]?.trim()
        if (edited) body.body = edited
      }
      const response = await fetch('/dashboard/api/session/wa-approve', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      })
      if (!response.ok) throw new Error(await response.text() || 'Approve failed')
      const payload = await response.json() as PendingPayload
      await mutatePending({ pending: payload.pending ?? [], count: payload.count ?? 0 }, false)
      if (!all) {
        setEdits(prev => {
          const next = { ...prev }
          delete next[id]
          return next
        })
      } else {
        setEdits({})
      }
    } catch (err) {
      setSendError(err instanceof Error ? err.message : 'Approve failed')
    } finally {
      setActingId('')
    }
  }

  async function discardDraft(id: string, all = false) {
    const key = all ? 'discard-all' : `discard-${id}`
    setActingId(key)
    setSendError('')
    try {
      const response = await fetch('/dashboard/api/session/wa-discard', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(all ? { phone, all: true } : { phone, id }),
      })
      if (!response.ok) throw new Error(await response.text() || 'Discard failed')
      const payload = await response.json() as PendingPayload
      await mutatePending({ pending: payload.pending ?? [], count: payload.count ?? 0 }, false)
      if (!all) {
        setEdits(prev => {
          const next = { ...prev }
          delete next[id]
          return next
        })
      } else {
        setEdits({})
      }
    } catch (err) {
      setSendError(err instanceof Error ? err.message : 'Discard failed')
    } finally {
      setActingId('')
    }
  }

  return <>
    <div className="conversation-heading">
      <button className="kiki-back" onClick={onBack} aria-label="Back to conversation"><ArrowLeft size={18}/></button>
      <span className="large-avatar"><Sparkles size={20}/></span>
      <div>
        <h2>Talk to Kiki · {name}</h2>
        <p>Ops control · prefs apply now · WhatsApp waits for your approval{meta?.model ? ` · ${meta.model}` : ''}</p>
      </div>
      <a className="conversation-badge talk-button" href={hermesUrl} target="_blank" rel="noopener noreferrer">
        Open Hermes <ArrowUpRight size={14}/>
      </a>
    </div>

    <div className="kiki-session">
      <div className="session-banner">Same live session as WhatsApp. Change language, tone, schedule, or memories — those apply immediately. When you ask Kiki to ping or send something, she drafts it here first; nothing goes to WhatsApp until you approve.</div>
      {latestInbound?.body && (
        <div className="context-message session-context">
          <span>RECENT WHATSAPP FROM {name.toUpperCase()}</span>
          <p>{latestInbound.body}</p>
          <small>{latestInbound.at}</small>
        </div>
      )}

      {pending.length > 0 && (
        <div className="wa-pending-panel" role="region" aria-label="WhatsApp drafts awaiting approval">
          <div className="wa-pending-head">
            <div>
              <strong>WhatsApp drafts</strong>
              <span>Approve when you are done talking — {pending.length} waiting</span>
            </div>
            <div className="wa-pending-actions">
              <button type="button" className="wa-approve" disabled={!!actingId} onClick={() => approveDraft('', true)}>
                {actingId === 'all' ? 'Sending…' : 'Approve all'}
              </button>
              <button type="button" className="wa-discard" disabled={!!actingId} onClick={() => discardDraft('', true)}>
                Discard all
              </button>
            </div>
          </div>
          <div className="wa-pending-list">
            {pending.map(item => (
              <div key={item.id} className="wa-pending-card">
                <textarea
                  aria-label="Edit WhatsApp draft"
                  value={edits[item.id] ?? item.body}
                  onChange={event => setEdits(prev => ({ ...prev, [item.id]: event.target.value }))}
                  rows={Math.min(8, Math.max(3, (edits[item.id] ?? item.body).split('\n').length + 1))}
                />
                <div className="wa-pending-card-actions">
                  <button type="button" className="wa-approve" disabled={!!actingId} onClick={() => approveDraft(item.id)}>
                    <Check size={14}/> {actingId === item.id ? 'Sending…' : 'Approve & send'}
                  </button>
                  <button type="button" className="wa-discard" disabled={!!actingId} onClick={() => discardDraft(item.id)}>
                    <Trash2 size={14}/> Discard
                  </button>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="message-area session-transcript" ref={scroller} role="region" aria-label="Hermes session transcript">
        {isLoading && !session ? (
          <div className="message-empty">Loading Hermes session...</div>
        ) : error ? (
          <div className="message-empty">Could not open this Hermes session. <button className="retry" onClick={() => mutate()}>Retry</button></div>
        ) : messages.length === 0 ? (
          <div className="message-empty">No Hermes turns yet for this chat.</div>
        ) : (
          <div className="message-stack">
            <div className="history-label"><span/>HERMES SESSION<span/></div>
            {messages.map((message, index) => {
              const role = message.role || 'assistant'
              const outgoing = role === 'user' || role === 'tool'
              const body = (message.content || '').trim()
              if (!body && !message.tool_name) return null
              return (
                <div key={message.id ?? `${role}-${index}`} className={`message-row ${outgoing ? 'outgoing' : ''}`}>
                  <div className="message-bubble">
                    {message.tool_name ? <span className="session-tool">tool · {message.tool_name}</span> : null}
                    {body ? <p>{body}</p> : null}
                    <time>{formatAt(message.timestamp)} · {role}</time>
                  </div>
                </div>
              )
            })}
            {(sending || isValidating) && (
              <div className="message-row">
                <div className="message-bubble session-pending"><LoaderCircle size={14} className="spinning"/> Working in Hermes...</div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>

    <form className="kiki-composer" onSubmit={onSubmit}>
      <input
        aria-label="Message Kiki"
        placeholder={sending ? 'Waiting for Hermes...' : `Message Kiki about ${name}`}
        value={draft}
        onChange={event => setDraft(event.target.value)}
        disabled={sending || !!error}
      />
      <button type="submit" disabled={sending || !draft.trim() || !!error}>{sending ? 'Sending' : 'Send'}</button>
    </form>
    {sendError ? <div className="session-send-error">{sendError}</div> : null}
  </>
}
