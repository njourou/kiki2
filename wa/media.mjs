// kiki2-wa media: inbound saves + outbound MEDIA: markers.
// Files always live under the user's own workspace (u_<digits>/). Never shared across users.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

export const WORKSPACES_ROOT = '/srv/kiki2/workspaces';
export const MAX_BYTES = 16 * 1024 * 1024;
export const MAX_FILES = 3;
export const INBOX_DIR = 'inbox';

const isPdf = (b) => b.subarray(0, 5).toString('latin1') === '%PDF-';
const isPng = (b) => b.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]));
const isJpeg = (b) => b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff;
const isZip = (b) => b[0] === 0x50 && b[1] === 0x4b; // docx/xlsx/odt
const isWebp = (b) => b.length >= 12 && b.subarray(0, 4).toString('latin1') === 'RIFF' && b.subarray(8, 12).toString('latin1') === 'WEBP';
const isGif = (b) => b.length >= 6 && (b.subarray(0, 6).toString('latin1') === 'GIF87a' || b.subarray(0, 6).toString('latin1') === 'GIF89a');
const isOgg = (b) => b.subarray(0, 4).toString('latin1') === 'OggS';
const isWav = (b) => b.length >= 12 && b.subarray(0, 4).toString('latin1') === 'RIFF' && b.subarray(8, 12).toString('latin1') === 'WAVE';
const isMp3 = (b) => (b[0] === 0x49 && b[1] === 0x44 && b[2] === 0x33) || (b[0] === 0xff && (b[1] & 0xe0) === 0xe0);
const isFtyp = (b) => b.length >= 12 && b.subarray(4, 8).toString('latin1') === 'ftyp'; // mp4/m4a
const isTexty = () => true; // txt/csv — no magic; size-capped elsewhere

export const TYPES = {
  '.pdf': { kind: 'document', mime: 'application/pdf', magic: isPdf },
  '.png': { kind: 'image', mime: 'image/png', magic: isPng },
  '.jpg': { kind: 'image', mime: 'image/jpeg', magic: isJpeg },
  '.jpeg': { kind: 'image', mime: 'image/jpeg', magic: isJpeg },
  '.webp': { kind: 'image', mime: 'image/webp', magic: isWebp },
  '.gif': { kind: 'image', mime: 'image/gif', magic: isGif },
  '.docx': { kind: 'document', mime: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document', magic: isZip },
  '.xlsx': { kind: 'document', mime: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', magic: isZip },
  '.mp3': { kind: 'audio', mime: 'audio/mpeg', magic: isMp3 },
  '.ogg': { kind: 'audio', mime: 'audio/ogg', magic: isOgg },
  '.opus': { kind: 'audio', mime: 'audio/ogg', magic: isOgg },
  '.m4a': { kind: 'audio', mime: 'audio/mp4', magic: isFtyp },
  '.wav': { kind: 'audio', mime: 'audio/wav', magic: isWav },
  '.mp4': { kind: 'video', mime: 'video/mp4', magic: isFtyp },
  '.txt': { kind: 'document', mime: 'text/plain', magic: isTexty },
  '.csv': { kind: 'document', mime: 'text/csv', magic: isTexty },
};

// MEDIA:/workspace/... (optionally wrapped in ` " ' or markdown emphasis). No spaces in paths.
const MARKER_RE = /[`"'*_]{0,3}MEDIA:\s*[`"']?(\/workspace\/[^\s`"'<>]+)[`"']?[*_]{0,3}/g;
const cleanPath = (p) => p.replace(/[.,;:!?)*_]+$/, '');
const ANY_MEDIA_RE = /[`"'*_]{0,3}MEDIA:\s*[`"']?[^\s`"'<>]*[`"']?[*_]{0,3}/g;

export function digitsOf(phone) { return String(phone || '').replace(/[^0-9]/g, ''); }

/** Split a reply into visible text + requested workspace paths. All MEDIA: tokens are stripped. */
export function extractMarkers(body) {
  const text = String(body || '');
  const paths = [];
  for (const m of text.matchAll(MARKER_RE)) { const p = cleanPath(m[1]); if (!paths.includes(p)) paths.push(p); }
  const visible = text.replace(MARKER_RE, '').replace(ANY_MEDIA_RE, '')
    .split('\n').map((l) => l.replace(/[ \t]+$/, '')).join('\n')
    .replace(/\n{3,}/g, '\n\n').trim();
  return { visible, paths };
}

/** Resolve one /workspace/... path for the recipient. Returns {ok, file?, reason?}. */
export function resolveOne(recipientPhone, wsPath, root = WORKSPACES_ROOT, workspaceId = '') {
  const d = digitsOf(recipientPhone);
  const wsId = String(workspaceId || '').trim() || ('u_' + d);
  if (!workspaceId && !/^\d{8,15}$/.test(d)) return { ok: false, reason: 'bad_recipient' };
  if (typeof wsPath !== 'string' || !wsPath.startsWith('/workspace/') || wsPath.includes('\0')) return { ok: false, reason: 'not_workspace_path' };
  const rel = path.posix.normalize(wsPath.slice('/workspace/'.length));
  if (!rel || rel === '.' || rel.startsWith('..') || path.posix.isAbsolute(rel) || rel.split('/').includes('..')) return { ok: false, reason: 'traversal' };
  const ext = path.posix.extname(rel).toLowerCase();
  const type = TYPES[ext];
  if (!type) return { ok: false, reason: 'type_not_allowed' };
  const wsRoot = path.join(root, wsId);
  let st;
  try { st = fs.lstatSync(wsRoot); } catch { return { ok: false, reason: 'no_workspace' }; }
  if (!st.isDirectory() || st.isSymbolicLink()) return { ok: false, reason: 'bad_workspace' };
  // Walk every component with lstat: any symlink => reject (even one pointing inside).
  let cur = wsRoot;
  const parts = rel.split('/');
  for (let i = 0; i < parts.length; i++) {
    cur = path.join(cur, parts[i]);
    let s;
    try { s = fs.lstatSync(cur); } catch { return { ok: false, reason: 'not_found' }; }
    if (s.isSymbolicLink()) return { ok: false, reason: 'symlink' };
    if (i < parts.length - 1 && !s.isDirectory()) return { ok: false, reason: 'not_found' };
  }
  let realRoot, real;
  try { realRoot = fs.realpathSync(wsRoot); real = fs.realpathSync(cur); } catch { return { ok: false, reason: 'not_found' }; }
  if (!real.startsWith(realRoot + path.sep)) return { ok: false, reason: 'outside_workspace' };
  let fd;
  try {
    fd = fs.openSync(real, fs.constants.O_RDONLY | fs.constants.O_NOFOLLOW | fs.constants.O_NONBLOCK);
    const fst = fs.fstatSync(fd);
    if (!fst.isFile()) return { ok: false, reason: 'not_regular_file' };
    if (fst.nlink > 1) return { ok: false, reason: 'hardlink' };
    if (fst.size <= 0) return { ok: false, reason: 'empty' };
    if (fst.size > MAX_BYTES) return { ok: false, reason: 'too_large' };
    const buf = Buffer.alloc(fst.size);
    let off = 0;
    while (off < fst.size) {
      const n = fs.readSync(fd, buf, off, fst.size - off, off);
      if (n <= 0) break;
      off += n;
    }
    if (off !== fst.size) return { ok: false, reason: 'short_read' };
    if (!type.magic(buf)) return { ok: false, reason: 'content_mismatch' };
    return { ok: true, file: { buffer: buf, kind: type.kind, mime: type.mime, fileName: path.posix.basename(rel), ext, size: fst.size } };
  } catch (e) {
    return { ok: false, reason: e && e.code === 'ELOOP' ? 'symlink' : 'read_error' };
  } finally {
    if (fd !== undefined) try { fs.closeSync(fd); } catch {}
  }
}

/** Full plan for one outbound message. */
export function planOutbound(recipientPhone, body, root = WORKSPACES_ROOT, workspaceId = '') {
  const { visible, paths } = extractMarkers(body);
  const files = [];
  const rejected = [];
  for (const p of paths.slice(0, MAX_FILES)) {
    const r = resolveOne(recipientPhone, p, root, workspaceId);
    if (r.ok) files.push(r.file); else rejected.push({ ext: path.posix.extname(p).toLowerCase(), reason: r.reason });
  }
  for (const p of paths.slice(MAX_FILES)) rejected.push({ ext: path.posix.extname(p).toLowerCase(), reason: 'too_many_files' });
  return { visible, files, rejected };
}

/** Map WhatsApp mimetype / filename to a safe extension we allow. */
export function extFromMime(mime, fileName = '') {
  const m = String(mime || '').toLowerCase().split(';')[0].trim();
  const fromName = path.posix.extname(String(fileName || '').replace(/\\/g, '/')).toLowerCase();
  if (fromName && TYPES[fromName]) return fromName;
  const map = {
    'image/jpeg': '.jpg', 'image/jpg': '.jpg', 'image/png': '.png', 'image/webp': '.webp', 'image/gif': '.gif',
    'application/pdf': '.pdf',
    'application/vnd.openxmlformats-officedocument.wordprocessingml.document': '.docx',
    'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': '.xlsx',
    'audio/mpeg': '.mp3', 'audio/mp3': '.mp3', 'audio/ogg': '.ogg', 'audio/opus': '.ogg',
    'audio/mp4': '.m4a', 'audio/aac': '.m4a', 'audio/wav': '.wav', 'audio/x-wav': '.wav',
    'video/mp4': '.mp4', 'video/3gpp': '.mp4',
    'text/plain': '.txt', 'text/csv': '.csv',
  };
  return map[m] || '';
}

function safeBase(name) {
  const base = path.posix.basename(String(name || 'file')).replace(/[^a-zA-Z0-9._-]+/g, '_').replace(/^\.+/, '');
  return (base || 'file').slice(0, 80);
}

/**
 * Save inbound bytes into the SENDER's workspace inbox only.
 * Returns {ok, wsPath?, absPath?, reason?}.
 */
export function saveInbound(senderPhone, buffer, opts = {}, root = WORKSPACES_ROOT) {
  const d = digitsOf(senderPhone);
  const wsId = String(opts.workspaceId || '').trim() || ('u_' + d);
  if (!opts.workspaceId && !/^\d{8,15}$/.test(d)) return { ok: false, reason: 'bad_sender' };
  if (!Buffer.isBuffer(buffer) || buffer.length <= 0) return { ok: false, reason: 'empty' };
  if (buffer.length > MAX_BYTES) return { ok: false, reason: 'too_large' };

  let ext = String(opts.ext || '').toLowerCase();
  if (!ext.startsWith('.')) ext = ext ? '.' + ext : '';
  if (!TYPES[ext]) {
    ext = extFromMime(opts.mime, opts.fileName);
  }
  if (!TYPES[ext]) return { ok: false, reason: 'type_not_allowed' };
  // Soft content check when magic is meaningful (skip for texty).
  if (ext !== '.txt' && ext !== '.csv' && !TYPES[ext].magic(buffer)) {
    // Stickers/images sometimes arrive with odd mime; try sniff.
    const sniffed = sniffExt(buffer);
    if (!sniffed || !TYPES[sniffed].magic(buffer)) return { ok: false, reason: 'content_mismatch' };
    ext = sniffed;
  }

  const wsRoot = path.join(root, wsId);
  try {
    const st = fs.lstatSync(wsRoot);
    if (!st.isDirectory() || st.isSymbolicLink()) return { ok: false, reason: 'bad_workspace' };
  } catch {
    return { ok: false, reason: 'no_workspace' };
  }

  const inbox = path.join(wsRoot, INBOX_DIR);
  try {
    fs.mkdirSync(inbox, { recursive: true, mode: 0o750 });
    const ist = fs.lstatSync(inbox);
    if (!ist.isDirectory() || ist.isSymbolicLink()) return { ok: false, reason: 'bad_inbox' };
  } catch {
    return { ok: false, reason: 'inbox_mkdir' };
  }

  const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19);
  const id = crypto.randomBytes(3).toString('hex');
  const base = safeBase(opts.fileName || ('wa-' + stamp));
  const stem = base.replace(/\.[^.]+$/, '') || 'wa';
  const fileName = `${stem}-${id}${ext}`;
  const abs = path.join(inbox, fileName);
  // Refuse overwrite / weird names.
  if (fileName.includes('..') || path.basename(fileName) !== fileName) return { ok: false, reason: 'bad_name' };

  let fd;
  try {
    fd = fs.openSync(abs, fs.constants.O_WRONLY | fs.constants.O_CREAT | fs.constants.O_EXCL | fs.constants.O_NOFOLLOW, 0o640);
    fs.writeSync(fd, buffer, 0, buffer.length, 0);
    fs.fchmodSync(fd, 0o640);
  } catch (e) {
    return { ok: false, reason: e && e.code === 'EEXIST' ? 'exists' : 'write_error' };
  } finally {
    if (fd !== undefined) try { fs.closeSync(fd); } catch {}
  }

  const wsPath = '/workspace/' + INBOX_DIR + '/' + fileName;
  return { ok: true, wsPath, absPath: abs, ext, size: buffer.length };
}

function sniffExt(buf) {
  if (isPng(buf)) return '.png';
  if (isJpeg(buf)) return '.jpg';
  if (isWebp(buf)) return '.webp';
  if (isGif(buf)) return '.gif';
  if (isPdf(buf)) return '.pdf';
  if (isOgg(buf)) return '.ogg';
  if (isWav(buf)) return '.wav';
  if (isMp3(buf)) return '.mp3';
  if (isFtyp(buf)) return '.mp4';
  if (isZip(buf)) return '.docx';
  return '';
}

/** Describe inbound WA content for the control-plane body (text + optional media). */
export function describeInboundAttachment(kind, wsPath, caption) {
  const cap = String(caption || '').trim();
  const label = kind || 'file';
  let line;
  if (!wsPath) {
    line = `[User sent a ${label}, but it could not be saved.]`;
  } else if (label === 'image' || label === 'sticker') {
    line = `[User sent a ${label}. Saved at ${wsPath} — this user's workspace only. Analyze it with vision_analyze on that path before answering; do not claim you cannot see it.]`;
  } else {
    line = `[User sent a ${label}. Saved at ${wsPath} — this user's workspace only.]`;
  }
  return cap ? `${cap}\n${line}` : line;
}
