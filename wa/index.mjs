// kiki2-wa: WhatsApp Web (Baileys, QR-linked) <-> kiki2 gateway bridge. Text only, owner allowlist, fail closed.
// Inbound  : WhatsApp -> POST http://127.0.0.1:8090/v1/inbound {phone, provider_msg_id, body}
//            Media (image/doc/audio/video/sticker) is downloaded into the SENDER's workspace inbox only.
// Outbound : poll GET http://127.0.0.1:8090/v1/sent -> WhatsApp; MEDIA:/workspace/... from RECIPIENT workspace only.
import fs from 'node:fs';
import path from 'node:path';
import pino from 'pino';
import QRCode from 'qrcode';
import * as B from '@whiskeysockets/baileys';
import { planOutbound, saveInbound, describeInboundAttachment, WORKSPACES_ROOT } from './media.mjs';
import { contactsOf, describeSharedContacts } from './contacts.mjs';
import { botIdentityKeys, groupAddressesKiki } from './group-gate.mjs';

const makeWASocket = B.default?.default || B.default || B.makeWASocket;
const {
  useMultiFileAuthState, DisconnectReason, fetchLatestBaileysVersion, fetchLatestWaWebVersion, Browsers, downloadMediaMessage,
} = B;

const AUTH_DIR = '/srv/kiki2/wa-auth';
const QR_PNG = '/srv/kiki2/wa-qr.png';
const STATE_DIR = '/srv/kiki2/var/wa';
const STATUS_FILE = path.join(STATE_DIR, 'status.json');
const PAIR_FILE = path.join(STATE_DIR, 'pair-code.txt');
const SEEN_FILE = path.join(STATE_DIR, 'seen-sent.json');
const GROUPS_FILE = path.join(STATE_DIR, 'groups.json');
const GW = (process.env.KIKI2_WA_GATEWAY_URL || 'http://127.0.0.1:8090').replace(/\/+$/, '');
const POLL_MS = 1500;

const log = pino({ level: process.env.KIKI2_WA_LOG_LEVEL || 'info' });
const quiet = pino({ level: 'silent' });

const digits = (s) => String(s || '').replace(/[^0-9]/g, '');
function loadAllowlist() {
  const raw = [process.env.KIKI2_OWNER_PHONE || '', process.env.KIKI2_WA_ALLOWLIST || ''].join(',');
  const set = new Set();
  for (const part of raw.split(/[,\s]+/)) {
    const d = digits(part);
    if (d.length >= 8 && d.length <= 15 && /^\+?[0-9 ()-]+$/.test(part.trim())) set.add(d);
  }
  return set;
}
const ALLOW = loadAllowlist();
// KIKI2_WA_ALLOW_ALL=1|true|yes|*  → accept inbound from any number (still fail-closed when unset).
const ALLOW_ALL = /^(1|true|yes|\*)$/i.test(String(process.env.KIKI2_WA_ALLOW_ALL || '').trim());
const MUTE_FILE = path.join(STATE_DIR, 'mute-phones.json');
function loadMute() {
  try {
    const raw = JSON.parse(fs.readFileSync(MUTE_FILE, 'utf8'));
    const arr = Array.isArray(raw) ? raw : (raw && raw.phones) || [];
    return new Set(arr.map((x) => digits(x)).filter((d) => d.length >= 8));
  } catch { return new Set(); }
}
let MUTE = loadMute();
setInterval(() => { MUTE = loadMute(); }, 5000).unref();

/** @type {Map<string, {jid:string,slug:string,phone:string,name:string}>} */
function loadGroups() {
  const byJid = new Map();
  try {
    const arr = JSON.parse(fs.readFileSync(GROUPS_FILE, 'utf8'));
    if (Array.isArray(arr)) {
      for (const g of arr) {
        if (g && g.jid && g.phone && g.slug) byJid.set(String(g.jid), g);
      }
    }
  } catch {}
  // Env override / union: KIKI2_WA_GROUP_ALLOWLIST=id@g.us,...
  const raw = process.env.KIKI2_WA_GROUP_ALLOWLIST || '';
  for (const part of raw.split(/[,\s]+/)) {
    const j = part.trim();
    if (!j.endsWith('@g.us')) continue;
    if (!byJid.has(j)) {
      const d = digits(j);
      byJid.set(j, { jid: j, slug: 'g' + d, phone: 'g:' + d, name: d });
    }
  }
  return byJid;
}
let GROUPS = loadGroups();
setInterval(() => { GROUPS = loadGroups(); }, 60000).unref();

const ignored = { notAllowed: 0, muted: 0, group: 0, groupNoMention: 0, status: 0, fromSelf: 0, empty: 0, unresolved: 0, mediaFail: 0 };
let paired = false;
let connState = 'starting';
function writeStatus(extra = {}) {
  try {
    fs.writeFileSync(STATUS_FILE, JSON.stringify({
      at: new Date().toISOString(), conn: connState, paired,
      allowlist_size: ALLOW.size, allow_all: ALLOW_ALL, group_allowlist_size: GROUPS.size, ignored, ...extra,
    }, null, 1));
  } catch (e) { log.warn({ err: String(e) }, 'status write failed'); }
}
setInterval(() => {
  const total = Object.values(ignored).reduce((a, b) => a + b, 0);
  if (total) log.info({ ignored }, 'ignored inbound counts (no bodies logged)');
  writeStatus();
}, 60000).unref();

// ---------- outbound: seen-set so history is never (re)sent ----------
let seen = new Set();
try { seen = new Set(JSON.parse(fs.readFileSync(SEEN_FILE, 'utf8'))); } catch {}
let seenPrimed = seen.size > 0;
function saveSeen() {
  const arr = [...seen].slice(-1000);
  seen = new Set(arr);
  fs.writeFileSync(SEEN_FILE, JSON.stringify(arr));
}
async function fetchSent() {
  const r = await fetch(GW + '/v1/sent', { signal: AbortSignal.timeout(5000) });
  if (!r.ok) throw new Error('sent http ' + r.status);
  const d = await r.json();
  return Array.isArray(d) ? d : [];
}

let sock = null;
async function pollOutbound() {
  try {
    const msgs = await fetchSent();
    if (!seenPrimed) { for (const m of msgs) seen.add(String(m.id)); seenPrimed = true; saveSeen(); return; }
    const fresh = msgs.filter((m) => !seen.has(String(m.id))).reverse(); // oldest first
    if (!fresh.length) return;
    if (!paired || !sock) return; // keep unseen until connected
    for (const m of fresh) {
      const rawPhone = String(m.phone || '');
      const isGroup = rawPhone.startsWith('g:');
      const d = digits(rawPhone);
      if (MUTE.has(d)) { seen.add(String(m.id)); log.info({ d }, 'outbound skipped: muted'); continue; }
      seen.add(String(m.id));
      let wsId = '';
      let jid = '';
      if (isGroup) {
        const g = [...GROUPS.values()].find((x) => x.phone === rawPhone || digits(x.jid) === d);
        if (!g) { log.info({ d }, 'outbound skipped: unknown group'); continue; }
        wsId = 'g_' + g.slug;
        jid = g.jid;
      } else {
        // Deliver anything the control plane queued (incl. relay_send to non-allowlisted contacts).
        // Inbound stay fail-closed via ALLOW + open-relay check.
        if (!d || d.length < 8) { log.info({}, 'outbound skipped: bad phone'); continue; }
        jid = await resolveOutboundJid(d);
        if (!jid) { log.info({ d }, 'outbound skipped: no whatsapp jid'); continue; }
      }
      // Files only from recipient's own workspace (u_<digits> or g_<slug>).
      const plan = planOutbound(d, String(m.body || ''), WORKSPACES_ROOT, wsId);
      const media = { files: plan.files.length, rejected: plan.rejected.map((r) => r.ext + ':' + r.reason) };
      try {
        if (typeof sock.assertSessions === 'function') {
          try { await sock.assertSessions([jid], true); } catch {}
        }
        if (plan.visible) await sock.sendMessage(jid, { text: plan.visible });
        for (const f of plan.files) {
          if (f.kind === 'image') await sock.sendMessage(jid, { image: f.buffer, mimetype: f.mime });
          else if (f.kind === 'audio') await sock.sendMessage(jid, { audio: f.buffer, mimetype: f.mime });
          else if (f.kind === 'video') await sock.sendMessage(jid, { video: f.buffer, mimetype: f.mime });
          else await sock.sendMessage(jid, { document: f.buffer, mimetype: f.mime, fileName: f.fileName });
        }
        if (plan.rejected.length && !plan.files.length && !plan.visible) {
          await sock.sendMessage(jid, { text: 'Sorry, I could not attach that file.' });
        }
        log.info({ id: m.id, len: plan.visible.length, media, group: isGroup, jid }, 'outbound delivered');
      } catch (e) {
        log.error({ id: m.id, err: String(e), jid }, 'outbound send failed');
      }
    }
    saveSeen();
  } catch (e) {
    log.debug({ err: String(e) }, 'poll failed');
  }
}
setInterval(pollOutbound, POLL_MS);

// ---------- inbound ----------
function innerMessage(msg) {
  const m = msg.message || {};
  return m.ephemeralMessage?.message
    || m.viewOnceMessage?.message
    || m.viewOnceMessageV2?.message
    || m.viewOnceMessageV2Extension?.message
    || m.documentWithCaptionMessage?.message
    || m;
}

function textOf(msg) {
  const inner = innerMessage(msg);
  return inner.conversation
    || inner.extendedTextMessage?.text
    || inner.imageMessage?.caption
    || inner.videoMessage?.caption
    || inner.documentMessage?.caption
    || '';
}

/** Detect downloadable media on a WA message. */
function mediaOf(msg) {
  const inner = innerMessage(msg);
  if (inner.imageMessage) {
    return { kind: 'image', meta: inner.imageMessage, mime: inner.imageMessage.mimetype, fileName: 'image', caption: inner.imageMessage.caption || '' };
  }
  if (inner.stickerMessage) {
    return { kind: 'sticker', meta: inner.stickerMessage, mime: inner.stickerMessage.mimetype || 'image/webp', fileName: 'sticker.webp', caption: '' };
  }
  if (inner.videoMessage) {
    return { kind: 'video', meta: inner.videoMessage, mime: inner.videoMessage.mimetype, fileName: 'video.mp4', caption: inner.videoMessage.caption || '' };
  }
  if (inner.audioMessage) {
    const pt = inner.audioMessage.ptt ? 'voice' : 'audio';
    return { kind: pt, meta: inner.audioMessage, mime: inner.audioMessage.mimetype, fileName: pt + '.ogg', caption: '' };
  }
  if (inner.documentMessage) {
    return {
      kind: 'document',
      meta: inner.documentMessage,
      mime: inner.documentMessage.mimetype,
      fileName: inner.documentMessage.fileName || 'document',
      caption: inner.documentMessage.caption || '',
    };
  }
  return null;
}

const LID_CACHE_FILE = path.join(STATE_DIR, 'lid-phone-cache.json');
/** @type {Map<string, string>} lidUser -> phone digits */
const lidPhoneCache = new Map();
try {
  const raw = JSON.parse(fs.readFileSync(LID_CACHE_FILE, 'utf8'));
  for (const [k, v] of Object.entries(raw || {})) {
    if (k && v) lidPhoneCache.set(String(k), digits(String(v)));
  }
} catch {}

function persistLidPhoneCache() {
  try {
    const obj = Object.fromEntries(lidPhoneCache.entries());
    fs.writeFileSync(LID_CACHE_FILE, JSON.stringify(obj), { mode: 0o640 });
  } catch {}
}

function rememberLidPhone(lidJid, phone) {
  const lidUser = String(lidJid || '').split('@')[0].split(':')[0];
  const d = digits(phone);
  if (!lidUser || !d) return;
  if (lidPhoneCache.get(lidUser) === d) return;
  lidPhoneCache.set(lidUser, d);
  persistLidPhoneCache();
  try {
    sock?.signalRepository?.lidMapping?.storeLIDPNMappings?.([
      { lid: `${lidUser}@lid`, pn: `${d}@s.whatsapp.net` },
    ]);
  } catch {}
}

/** Prefer LID jid when WhatsApp has migrated the PN → otherwise PN @s.whatsapp.net. */
async function resolveOutboundJid(phoneDigits) {
  const d = digits(phoneDigits);
  if (!d) return '';
  const pn = `${d}@s.whatsapp.net`;

  // Reverse of inbound cache.
  for (const [lidUser, phone] of lidPhoneCache.entries()) {
    if (phone === d) return `${lidUser}@lid`;
  }

  // Auth-state mapping file written by Baileys (lid-mapping-<pn>.json → "lidUser").
  try {
    const mapped = JSON.parse(fs.readFileSync(path.join(AUTH_DIR, `lid-mapping-${d}.json`), 'utf8'));
    const lidUser = digits(mapped);
    if (lidUser) {
      rememberLidPhone(`${lidUser}@lid`, d);
      return `${lidUser}@lid`;
    }
  } catch {}

  try {
    const lid = await sock?.signalRepository?.lidMapping?.getLIDForPN?.(pn);
    if (lid && String(lid).includes('@lid')) {
      rememberLidPhone(lid, d);
      return String(lid);
    }
  } catch {}

  try {
    const hits = await sock.onWhatsApp(d);
    const hit = Array.isArray(hits) ? hits.find((x) => x?.exists && x?.jid) : null;
    if (hit?.jid) {
      if (String(hit.jid).endsWith('@lid')) rememberLidPhone(hit.jid, d);
      return hit.jid;
    }
  } catch {}

  return pn;
}

async function senderPhone(key) {
  const cands = [
    key.remoteJid, key.remoteJidAlt, key.senderPn, key.participant, key.participantAlt,
    key.participantPn, key.sender_pn, key.participant_pn,
  ].filter(Boolean);
  let phone = '';
  for (const j of cands) {
    if (String(j).endsWith('@s.whatsapp.net') || String(j).endsWith('@hosted')) {
      phone = digits(String(j).split('@')[0].split(':')[0]);
      if (phone) break;
    }
  }
  const lid = cands.find((j) => String(j).endsWith('@lid') || String(j).endsWith('@hosted.lid'));
  if (!phone && lid && sock?.signalRepository?.lidMapping?.getPNForLID) {
    try {
      const pn = await sock.signalRepository.lidMapping.getPNForLID(lid);
      if (pn) phone = digits(String(pn).split('@')[0].split(':')[0]);
    } catch {}
  }
  if (!phone && lid) {
    const lidUser = String(lid).split('@')[0].split(':')[0];
    phone = lidPhoneCache.get(lidUser) || '';
  }
  if (phone && lid) rememberLidPhone(lid, phone);
  return phone;
}

async function downloadAndSave(msg, phone, media, workspaceId = '') {
  const buf = await downloadMediaMessage(
    msg,
    'buffer',
    {},
    { logger: quiet, reuploadRequest: sock.updateMediaMessage },
  );
  if (!Buffer.isBuffer(buf)) return { ok: false, reason: 'not_buffer' };
  return saveInbound(phone, buf, {
    mime: media.mime,
    fileName: media.fileName,
    workspaceId,
  }, WORKSPACES_ROOT);
}

async function forwardInbound(phoneKey, providerMsgId, body, extraLog = {}) {
  body = String(body || '').trim();
  if (!body) { ignored.empty++; return; }
  try {
    const r = await fetch(GW + '/v1/inbound', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone: phoneKey, provider_msg_id: providerMsgId, body }),
      signal: AbortSignal.timeout(10000),
    });
    log.info({ status: r.status, len: body.length, ...extraLog }, 'inbound forwarded');
  } catch (e) {
    log.error({ err: String(e) }, 'inbound forward failed');
  }
}

async function onInbound(msg) {
  const key = msg.key || {};
  const jid = String(key.remoteJid || '');
  if (key.fromMe) { ignored.fromSelf++; return; }
  if (jid === 'status@broadcast' || jid.endsWith('@broadcast')) { ignored.status++; return; }
  if (jid.endsWith('@newsletter')) { ignored.group++; return; }

  // Allowlisted WhatsApp groups only (fail closed). Answer only when @-tagged / named / reply-to-Kiki.
  if (jid.endsWith('@g.us')) {
    const g = GROUPS.get(jid);
    if (!g) { ignored.group++; return; }
    const botKeys = botIdentityKeys(sock?.user);
    if (!groupAddressesKiki(msg, innerMessage, textOf, botKeys)) {
      ignored.groupNoMention++;
      return;
    }
    const sender = await senderPhone(key);
    let caption = textOf(msg).trim();
    const media = mediaOf(msg);
    let body = caption;
    if (media) {
      try {
        const saved = await downloadAndSave(msg, g.phone, media, 'g_' + g.slug);
        if (saved.ok) {
          body = describeInboundAttachment(media.kind, saved.wsPath, caption);
        } else {
          ignored.mediaFail++;
          body = describeInboundAttachment(media.kind, '', caption);
        }
      } catch (e) {
        ignored.mediaFail++;
        body = describeInboundAttachment(media.kind, '', caption);
        log.error({ err: String(e) }, 'group media download failed');
      }
    }
    if (sender) body = `[from +${sender}] ${body}`.trim();
    await forwardInbound(g.phone, 'wa-' + key.id, body, { group: g.slug, hasMedia: !!media });
    return;
  }

  const phone = await senderPhone(key);
  if (!phone) {
    ignored.unresolved++;
    log.warn({
      jid,
      alt: key.remoteJidAlt || '',
      participant: key.participant || '',
      pushName: msg.pushName || '',
      id: key.id || '',
    }, 'inbound unresolved (no phone for LID)');
    return;
  }
  if (MUTE.has(phone)) { ignored.muted = (ignored.muted || 0) + 1; return; }
  if (!ALLOW_ALL && !ALLOW.has(phone)) {
    // Open relay recipients may reply without being permanently allowlisted.
    const open = await relayOpenFor('+' + phone);
    if (!open) { ignored.notAllowed++; return; }
  }

  const shared = contactsOf(msg, innerMessage);
  if (shared) {
    const body = describeSharedContacts(shared);
    await forwardInbound('+' + phone, 'wa-' + key.id, body, { hasContact: true, n: shared.contacts.length });
    return;
  }

  const media = mediaOf(msg);
  let caption = textOf(msg).trim();
  let body = caption;

  if (media) {
    try {
      const saved = await downloadAndSave(msg, phone, media);
      if (saved.ok) {
        body = describeInboundAttachment(media.kind, saved.wsPath, caption);
        log.info({ kind: media.kind, ext: saved.ext, size: saved.size }, 'inbound media saved to user inbox');
      } else {
        ignored.mediaFail++;
        body = describeInboundAttachment(media.kind, '', caption);
        log.warn({ kind: media.kind, reason: saved.reason }, 'inbound media save failed');
      }
    } catch (e) {
      ignored.mediaFail++;
      body = describeInboundAttachment(media.kind, '', caption);
      log.error({ err: String(e) }, 'inbound media download failed');
    }
  }

  await forwardInbound('+' + phone, 'wa-' + key.id, body, { hasMedia: !!media });
}

/** True when this phone has an open relay slot (control plane). */
async function relayOpenFor(phoneE164) {
  try {
    const u = GW + '/v1/relay-open?phone=' + encodeURIComponent(phoneE164);
    const r = await fetch(u, { signal: AbortSignal.timeout(3000) });
    if (!r.ok) return false;
    const d = await r.json();
    return !!d?.open;
  } catch {
    return false;
  }
}

// ---------- connection ----------
let pairRequested = false;
async function start() {
  const { state, saveCreds } = await useMultiFileAuthState(AUTH_DIR);
  let version;
  // Prefer live WhatsApp Web revision (avoids 405 client_too_old), then Baileys repo default.
  try {
    if (typeof fetchLatestWaWebVersion === 'function') {
      const live = await fetchLatestWaWebVersion();
      if (live?.version) version = live.version;
    }
  } catch (e) { log.warn({ err: String(e) }, 'fetchLatestWaWebVersion failed'); }
  if (!version) {
    try { ({ version } = await fetchLatestBaileysVersion()); } catch {}
  }
  log.info({ version }, 'whatsapp web version');
  sock = makeWASocket({
    ...(version ? { version } : {}),
    auth: state,
    logger: quiet,
    browser: Browsers?.macOS ? Browsers.macOS('Chrome') : (Browsers?.ubuntu ? Browsers.ubuntu('Chrome') : ['Mac OS', 'Chrome', '14.0.0']),
    markOnlineOnConnect: false,
    syncFullHistory: false,
    printQRInTerminal: false,
    generateHighQualityLinkPreview: false,
  });
  sock.ev.on('creds.update', saveCreds);
  sock.ev.on('connection.update', async (u) => {
    const { connection, lastDisconnect, qr } = u;
    if (qr && !state.creds.registered) {
      try {
        await QRCode.toFile(QR_PNG, qr, { type: 'png', width: 512, margin: 2 });
        log.info('new pairing QR written to ' + QR_PNG);
        writeStatus({ qr_written_at: new Date().toISOString() });
      } catch (e) { log.error({ err: String(e) }, 'qr write failed'); }
      const pairPhone = digits(process.env.KIKI2_WA_PAIR_PHONE || '');
      if (pairPhone && !pairRequested && typeof sock.requestPairingCode === 'function') {
        pairRequested = true;
        try {
          const code = await sock.requestPairingCode(pairPhone);
          fs.writeFileSync(PAIR_FILE, code + '\n', { mode: 0o600 });
          log.info('pairing code written to ' + PAIR_FILE);
        } catch (e) { log.error({ err: String(e) }, 'pairing code request failed'); }
      }
    }
    if (connection === 'open') {
      paired = true; connState = 'open';
      try { fs.writeFileSync(QR_PNG, ''); } catch {}
      log.info({ allowlist_size: ALLOW.size }, 'whatsapp connected');
      writeStatus();
    } else if (connection === 'close') {
      paired = false; connState = 'closed';
      const code = lastDisconnect?.error?.output?.statusCode;
      const errMsg = lastDisconnect?.error?.message || String(lastDisconnect?.error || '');
      writeStatus({ last_close_code: code, last_close_error: String(errMsg).slice(0, 240) });
      if (code === DisconnectReason.loggedOut) {
        log.error('logged out: wipe /srv/kiki2/wa-auth and restart kiki2-wa to re-pair; exiting');
        process.exit(3);
      }
      log.warn({ code, err: String(errMsg).slice(0, 240) }, 'connection closed; reconnecting');
      try { sock?.end?.(); } catch {}
      sock = null;
      const delay = (code === 405 || code === 503) ? 20000 : 8000;
      setTimeout(() => start().catch((e) => { log.error({ err: String(e) }, 'restart failed'); process.exit(1); }), delay);
    }
  });
  sock.ev.on('messages.upsert', async ({ messages, type }) => {
    if (type !== 'notify') return;
    for (const m of messages) await onInbound(m).catch((e) => log.error({ err: String(e) }, 'inbound error'));
  });
}

fs.mkdirSync(STATE_DIR, { recursive: true, mode: 0o750 });
log.info({ allowlist_size: ALLOW.size, allow_all: ALLOW_ALL, gateway: GW },
  ALLOW_ALL ? 'kiki2-wa starting: ALLOW_ALL (any inbound phone accepted)'
    : (ALLOW.size ? 'kiki2-wa starting' : 'kiki2-wa starting: allowlist EMPTY, all inbound ignored and no outbound (fail closed)'));
writeStatus();
start().catch((e) => { log.error({ err: String(e) }, 'fatal'); process.exit(1); });
