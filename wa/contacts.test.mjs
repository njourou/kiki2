// Run: node contacts.test.mjs
import { parseVCard, contactsOf, describeSharedContacts, normalizePhone } from './contacts.mjs';

let failed = 0;
function ok(cond, msg) {
  if (!cond) { console.error('FAIL', msg); failed++; }
  else console.log('ok', msg);
}

ok(normalizePhone('0712345678') === '+254712345678', 'kenya local 07');
ok(normalizePhone('254712345678') === '+254712345678', 'kenya intl');
ok(normalizePhone('+254 712 345 678') === '+254712345678', 'spaced');

const vcard = `BEGIN:VCARD
VERSION:3.0
N:Doe;Jane;;;
FN:Jane Doe
TEL;type=CELL;type=VOICE;waid=254712345678:+254 712 345 678
END:VCARD`;
const p = parseVCard(vcard);
ok(p.name === 'Jane Doe', 'FN name');
ok(p.phones.includes('+254712345678'), 'waid phone');

const msg = {
  message: {
    contactMessage: {
      displayName: 'Jane Doe',
      vcard,
    },
  },
};
const bundle = contactsOf(msg, (m) => m.message);
ok(bundle && bundle.contacts.length === 1, 'contactMessage bundle');
const body = describeSharedContacts(bundle);
ok(body.includes('[shared contact') && body.includes('+254712345678') && body.includes('relay_preview'), 'describe body');

const multi = {
  message: {
    contactsArrayMessage: {
      displayName: '2 contacts',
      contacts: [
        { displayName: 'A', vcard: 'BEGIN:VCARD\nFN:A\nTEL;waid=254700000001:+254700000001\nEND:VCARD' },
        { displayName: 'B', vcard: 'BEGIN:VCARD\nFN:B\nTEL;waid=254700000002:+254700000002\nEND:VCARD' },
      ],
    },
  },
};
ok(contactsOf(multi, (m) => m.message).contacts.length === 2, 'contactsArray');

if (failed) { console.error(failed, 'failed'); process.exit(1); }
console.log('all passed');
