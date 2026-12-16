'use client'

import { useDeferredValue, useState } from 'react'
import useSWR from 'swr'
import { ArrowLeft, ArrowUpRight, ChevronDown, Inbox, Menu, MessageCircle, MessagesSquare, RefreshCw, Search, ShieldCheck, Sparkles, UsersRound, X } from 'lucide-react'
import { ConversationThread, type ThreadResponse } from './conversation-thread'
import { KikiConversation } from './kiki-conversation'
import { sampleChats, sampleThreads } from '@/lib/sample-conversations'
import { useInboxLive } from '@/lib/use-inbox-live'

type Chat = { phone: string; label: string; is_group?: boolean; last_dir?: string; last_at?: string; last_body?: string }
type ChatsResponse = { chats: Chat[] }

async function fetcher<T>(url: string): Promise<T> {
  const response = await fetch(url, { credentials: 'same-origin' })
  if (!response.ok) throw new Error('Unable to connect to the inbox API')
  return response.json()
}

function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map(part => part[0]).join('').toUpperCase() || '?'
}

export function InboxDashboard() {
  const [query, setQuery] = useState('')
  const [activePhone, setActivePhone] = useState('')
  const [mobileList, setMobileList] = useState(true)
  const [talkMode, setTalkMode] = useState(false)
  const deferredQuery = useDeferredValue(query.trim())
  const { data, error, isLoading, isValidating, mutate } = useSWR<ChatsResponse>(`/dashboard/api/chats?limit=100&q=${encodeURIComponent(deferredQuery)}`, fetcher, { refreshInterval: 30000, shouldRetryOnError: false })
  const showingSample = !!error && !data
  const selectedPhone = showingSample
    ? (activePhone.startsWith('sample-') ? activePhone : sampleChats[0].phone)
    : (activePhone.startsWith('sample-') ? '' : activePhone)
  const { data: thread, error: threadError, isLoading: threadLoading, mutate: mutateThread } = useSWR<ThreadResponse>(selectedPhone && !showingSample ? `/dashboard/api/messages?phone=${encodeURIComponent(selectedPhone)}&limit=200` : null, fetcher, { refreshInterval: 30000, shouldRetryOnError: false })
  const chats: Chat[] = showingSample ? sampleChats.filter(chat => `${chat.label} ${chat.phone}`.toLowerCase().includes(deferredQuery.toLowerCase())) : data?.chats ?? []
  const activeChat = (showingSample ? sampleChats : chats).find(chat => chat.phone === selectedPhone)

  useInboxLive(() => {
    void mutate()
    if (selectedPhone && !showingSample) void mutateThread()
  }, !showingSample)

  function selectChat(phone: string) {
    setActivePhone(phone)
    setTalkMode(false)
    setMobileList(false)
  }

  return (
    <div className="dashboard font-sans">
      <aside className="sidebar" aria-label="Workspace navigation">
        <div className="brand"><span className="brand-mark"><MessageCircle size={20} strokeWidth={2.5} /></span><span>kiki<span className="brand-dot">.</span></span></div>
        <div className="workspace-label">WORKSPACE</div>
        <div className="workspace-card"><span className="workspace-icon"><Sparkles size={17} /></span><span className="workspace-copy"><strong>Kiki workspace</strong><small>Your conversations</small></span><ChevronDown size={15} /></div>
        <div className="nav-active"><Inbox size={18} /><span>Inbox</span><span className="nav-count">{data || showingSample ? chats.length : '—'}</span></div>
        <div className="sidebar-bottom"><div className="sidebar-note"><span className="note-icon"><Sparkles size={17}/></span><strong>Token balance</strong><p>{showingSample ? 'Balance unavailable until Kiki is connected.' : 'Connected to live inbox.'}</p><button className="increase-tokens" disabled title="Connect Kiki to increase tokens">Increase tokens</button></div><div className="profile"><span className="profile-avatar">K</span><span><strong>Kiki inbox</strong><small>Workspace</small></span><ChevronDown size={16}/></div></div>
      </aside>
      <section className={`inbox-panel ${!mobileList ? 'mobile-hidden' : ''}`} aria-label="Conversations">
        <div className="inbox-heading"><div><h1>Inbox <span className="heading-count">{data || showingSample ? chats.length : '—'}</span></h1><p>All your conversations in one place.</p></div><button className="icon-button refresh" onClick={() => mutate()} aria-label="Refresh conversations" title="Refresh conversations"><RefreshCw size={17} className={isValidating ? 'spinning' : ''}/></button></div>
        <div className="search-wrap"><Search size={17}/><label className="sr-only" htmlFor="search">Search name or phone</label><input id="search" placeholder="Search conversations..." value={query} onChange={event => setQuery(event.target.value)} />{query && <button onClick={() => setQuery('')} aria-label="Clear search"><X size={15}/></button>}</div>
        <div className="list-toolbar"><div className="list-tab">All conversations <span>{data || showingSample ? chats.length : '—'}</span></div><span className="list-hint">RECENT</span></div>
        <div className="chat-list" aria-live="polite">
          {isLoading && !data ? <div className="list-message">Loading conversations...</div> : chats.length === 0 ? <div className="list-message"><span className="list-message-icon"><Search size={20}/></span><strong>No conversations found</strong><p>{query ? 'Try a different name or phone number.' : 'New conversations will appear here.'}</p></div> : chats.map(chat => <button key={chat.phone} className={`chat-row ${chat.phone === selectedPhone ? 'selected' : ''}`} onClick={() => selectChat(chat.phone)}><span className="chat-avatar">{initials(chat.label || chat.phone)}</span><span className="chat-content"><span className="chat-top"><strong>{chat.label || chat.phone}</strong><time>{chat.last_at}</time></span><span className="chat-preview">{chat.last_dir === 'out' ? 'You: ' : ''}{chat.last_body || 'No messages yet'}</span>{chat.is_group && <span className="group-tag"><UsersRound size={12}/> Group</span>}</span></button>)}
        </div>
        {showingSample && <div className="sample-notice"><div><strong>Sample conversations</strong><span>Live inbox not connected</span></div><button onClick={() => mutate()}>Retry connection</button></div>}
        <div className="list-footer"><span className={`status-dot ${error ? 'offline' : ''}`}></span>{showingSample ? 'Viewing sample data' : error ? 'Connection unavailable' : isLoading ? 'Connecting...' : 'Inbox connected · live'}<span className="footer-spacer"/><ShieldCheck size={14}/> <span>Private workspace</span></div>
      </section>
      <main className={`thread-panel ${mobileList ? 'mobile-hidden' : ''}`}>
        {selectedPhone ? talkMode ? <KikiConversation name={thread?.user?.name || activeChat?.label || selectedPhone} phone={selectedPhone} data={showingSample ? sampleThreads[selectedPhone] : thread} onBack={() => setTalkMode(false)} /> : <ConversationThread key={selectedPhone} phone={selectedPhone} chatLabel={activeChat?.label} data={showingSample ? sampleThreads[selectedPhone] : thread} error={!showingSample && !!threadError} loading={!showingSample && threadLoading} onBack={() => setMobileList(true)} onTalk={() => setTalkMode(true)} /> : <><div className="thread-empty"><div className="empty-art"><span className="art-back"><MessageCircle size={39} strokeWidth={1.3}/></span><span className="art-front"><MessagesSquare size={40} strokeWidth={1.4}/></span><span className="art-spark"><Sparkles size={16}/></span></div><span className="empty-kicker">YOUR INBOX, SIMPLIFIED</span><h2>Good conversations<br/>start here.</h2><p>Select a conversation from your inbox to see the full message history.</p><div className="empty-tip"><span><ArrowLeft size={15}/></span> Choose a conversation to get started</div></div><div className="thread-bottom"><span>Made for meaningful conversations</span><span>KIKI INBOX <ArrowUpRight size={13}/></span></div></>}
      </main>
      {!mobileList && !activePhone && <button className="mobile-menu" onClick={() => setMobileList(true)}><Menu size={18}/> Conversations</button>}
    </div>
  )
}
