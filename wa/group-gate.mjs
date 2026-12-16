// Group reply gate: only forward when Kiki is @-tagged or mentioned by name.

/**
 * Collect digits / bare JIDs that identify the linked WhatsApp account.
 * @param {{ id?: string, lid?: string } | null | undefined} me
 * @returns {Set<string>}
 */
export function botIdentityKeys(me) {
  const keys = new Set();
  if (!me) return keys;
  for (const raw of [me.id, me.lid]) {
    const j = String(raw || '').trim();
    if (!j) continue;
    keys.add(j);
    const at = j.indexOf('@');
    if (at > 0) {
      const user = j.slice(0, at).split(':')[0];
      const server = j.slice(at + 1);
      keys.add(`${user}@${server}`);
      const d = user.replace(/[^0-9]/g, '');
      if (d) keys.add(d);
    } else {
      const d = j.replace(/[^0-9]/g, '');
      if (d) keys.add(d);
    }
  }
  return keys;
}

function jidMatchesBot(jid, botKeys) {
  const j = String(jid || '').trim();
  if (!j || !botKeys.size) return false;
  if (botKeys.has(j)) return true;
  const at = j.indexOf('@');
  if (at > 0) {
    const user = j.slice(0, at).split(':')[0];
    const server = j.slice(at + 1);
    if (botKeys.has(`${user}@${server}`)) return true;
    const d = user.replace(/[^0-9]/g, '');
    if (d && botKeys.has(d)) return true;
  }
  const d = j.replace(/[^0-9]/g, '');
  return !!(d && botKeys.has(d));
}

function contextInfoOf(inner) {
  if (!inner || typeof inner !== 'object') return null;
  return inner.extendedTextMessage?.contextInfo
    || inner.imageMessage?.contextInfo
    || inner.videoMessage?.contextInfo
    || inner.documentMessage?.contextInfo
    || inner.audioMessage?.contextInfo
    || inner.stickerMessage?.contextInfo
    || null;
}

/** True when the text addresses Kiki by name (not only as a substring of another word). */
export function textMentionsKiki(text) {
  const t = String(text || '');
  // @Kiki, Kiki, kiki: — avoid matching unrelated words
  return /(?:^|[^a-z0-9])@?kiki(?:[^a-z0-9]|$)/i.test(t);
}

/**
 * @param {object} msg Baileys WAMessage
 * @param {(msg: object) => object} innerMessage
 * @param {(msg: object) => string} textOf
 * @param {Set<string>} botKeys
 */
export function groupAddressesKiki(msg, innerMessage, textOf, botKeys) {
  const inner = innerMessage(msg);
  const ctx = contextInfoOf(inner);
  const mentioned = ctx?.mentionedJid;
  if (Array.isArray(mentioned)) {
    for (const j of mentioned) {
      if (jidMatchesBot(j, botKeys)) return true;
    }
  }
  // Reply to one of Kiki's messages
  if (ctx?.participant && jidMatchesBot(ctx.participant, botKeys) && ctx.quotedMessage) {
    return true;
  }
  return textMentionsKiki(textOf(msg));
}
