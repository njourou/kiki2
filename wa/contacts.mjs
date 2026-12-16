// Parse WhatsApp contactMessage / contactsArrayMessage into plain text for the control plane.
// No OCR — vCards are structured; extract FN + TEL only.

/** @param {string} vcard */
export function parseVCard(vcard) {
  const raw = String(vcard || '');
  let name = '';
  const phones = [];
  for (const line of raw.split(/\r?\n/)) {
    const t = line.trim();
    if (!t || t.startsWith('BEGIN:') || t.startsWith('END:') || t.startsWith('VERSION:')) continue;
    const idx = t.indexOf(':');
    if (idx < 0) continue;
    const left = t.slice(0, idx);
    const value = t.slice(idx + 1).trim();
    const key = left.split(';')[0].toUpperCase();
    if (key === 'FN' && value && !name) name = value;
    else if (key === 'N' && value && !name) {
      // N:Last;First;...
      const parts = value.split(';').filter(Boolean);
      name = parts.length >= 2 ? `${parts[1]} ${parts[0]}`.trim() : parts[0] || '';
    } else if (key === 'TEL' && value) {
      const digits = value.replace(/[^0-9+]/g, '');
      if (digits.length >= 8) phones.push(normalizePhone(digits));
    } else if (key === 'ITEM1.TEL' && value) {
      const digits = value.replace(/[^0-9+]/g, '');
      if (digits.length >= 8) phones.push(normalizePhone(digits));
    }
  }
  // WA often embeds waid= in TEL params: TEL;waid=2547...:+2547...
  for (const line of raw.split(/\r?\n/)) {
    const m = line.match(/waid=(\d{8,15})/i);
    if (m) phones.push(normalizePhone(m[1]));
  }
  const uniq = [...new Set(phones.filter(Boolean))];
  return { name: name.trim(), phones: uniq };
}

export function normalizePhone(p) {
  let d = String(p || '').replace(/[^0-9+]/g, '');
  if (d.startsWith('+')) d = d.slice(1);
  d = d.replace(/\D/g, '');
  if (!d) return '';
  // Kenya local 07… → 2547…
  if (d.length === 10 && d.startsWith('0')) d = '254' + d.slice(1);
  if (d.length === 9 && d.startsWith('7')) d = '254' + d;
  return '+' + d;
}

/**
 * @param {any} msg Baileys WAMessage
 * @param {(msg:any)=>any} innerMessage
 * @returns {{displayName:string, contacts:{name:string,phones:string[],vcard:string}[]}|null}
 */
export function contactsOf(msg, innerMessage) {
  const inner = typeof innerMessage === 'function' ? innerMessage(msg) : (msg?.message || {});
  if (inner.contactMessage) {
    const cm = inner.contactMessage;
    const parsed = parseVCard(cm.vcard || '');
    const name = (cm.displayName || parsed.name || '').trim();
    return {
      displayName: name,
      contacts: [{ name: name || parsed.name, phones: parsed.phones, vcard: cm.vcard || '' }],
    };
  }
  if (inner.contactsArrayMessage) {
    const arr = inner.contactsArrayMessage;
    const list = Array.isArray(arr.contacts) ? arr.contacts : [];
    const contacts = list.map((c) => {
      const parsed = parseVCard(c?.vcard || '');
      const name = (c?.displayName || parsed.name || '').trim();
      return { name: name || parsed.name, phones: parsed.phones, vcard: c?.vcard || '' };
    }).filter((c) => c.name || c.phones.length);
    if (!contacts.length) return null;
    return { displayName: (arr.displayName || '').trim(), contacts };
  }
  return null;
}

/** Human + machine-readable body for Hermes / save_contact / relay. */
export function describeSharedContacts(bundle) {
  if (!bundle?.contacts?.length) return '';
  const lines = ['[shared contact — structured vCard, not an image; no OCR needed]'];
  for (const c of bundle.contacts) {
    const name = c.name || bundle.displayName || 'Unknown';
    const phone = c.phones[0] || '';
    lines.push(`name: ${name}`);
    if (phone) lines.push(`phone: ${phone}`);
    else lines.push('phone: (none found in vCard)');
    if (c.phones.length > 1) lines.push(`other_phones: ${c.phones.slice(1).join(', ')}`);
  }
  lines.push('If the user wants you to text them: save_contact, then relay_preview with a draft, wait for confirm, then relay_send.');
  return lines.join('\n');
}
