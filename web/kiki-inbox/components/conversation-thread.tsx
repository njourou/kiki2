'use client'

import { ArrowLeft, FileText, MessageCircle, ShieldCheck } from 'lucide-react'

type Media = { kind?: string; url?: string; path?: string }
type Message = { id?: string | number; direction?: string; body?: string; at?: string; media?: Media[] }
export type ThreadResponse = { user?: { name?: string; phone?: string; role?: string }; messages?: Message[] }

function safeUrl(value?: string) {
  if (!value) return null
  try {
    const url = new URL(value, window.location.origin)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null
  } catch { return null }
}

export function ConversationThread({ phone, chatLabel, data, error, loading, onBack, onTalk }: { phone: string; chatLabel?: string; data?: ThreadResponse; error: boolean; loading: boolean; onBack: () => void; onTalk: () => void }) {
  const name = data?.user?.name || chatLabel || data?.user?.phone || phone
  const initials = name.split(/\s+/).slice(0, 2).map(part => part[0]).join('').toUpperCase()
  return <>
    <div className="conversation-heading">
      <button className="back-button" onClick={onBack} aria-label="Back to conversations"><ArrowLeft size={19}/></button>
      <span className="large-avatar">{initials}</span>
      <div><h2>{name}</h2><p>{data?.user?.phone || phone}{data?.user?.role ? ` · ${data.user.role}` : ''}</p></div>
      <button className="conversation-badge talk-button" onClick={onTalk}><MessageCircle size={14}/> Talk to Kiki</button>
    </div>
    <div className="message-area" role="region" aria-label="Conversation history" tabIndex={0}>
      {loading ? <div className="message-empty">Loading messages...</div> : error ? <div className="message-empty">Unable to load this conversation. Please try again.</div> : !data?.messages?.length ? <div className="message-empty">No messages yet.</div> : <div className="message-stack"><div className="history-label"><span/>CONVERSATION HISTORY<span/></div>{data.messages.map((message, index) => <div key={message.id ?? `${message.at}-${index}`} className={`message-row ${message.direction === 'out' ? 'outgoing' : ''}`}><div className="message-bubble">{message.media?.map((media, mediaIndex) => { const url = safeUrl(media.url); if (!url) return null; if (media.kind === 'image') return <a key={mediaIndex} href={url} target="_blank" rel="noopener noreferrer"><img src={url} alt="Image attachment" loading="lazy" /></a>; if (media.kind === 'video') return <video key={mediaIndex} controls src={url} preload="metadata"/>; return <a key={mediaIndex} className="attachment" href={url} target="_blank" rel="noopener noreferrer"><FileText size={16}/>{media.path?.split('/').pop() || 'View attachment'}</a> })}{message.body && <p>{message.body}</p>}<time>{message.at} · {message.direction === 'out' ? 'Sent' : 'Received'}</time></div></div>)}</div>}
    </div>
    <div className="read-only-bar"><ShieldCheck size={16}/><span>This is a read-only view of your conversation history.</span></div>
  </>
}
