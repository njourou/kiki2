import { botIdentityKeys, textMentionsKiki, groupAddressesKiki } from './group-gate.mjs';

function ok(cond, msg) {
  if (!cond) {
    console.error('FAIL:', msg);
    process.exitCode = 1;
  } else {
    console.log('ok:', msg);
  }
}

const keys = botIdentityKeys({ id: '254712345678:12@s.whatsapp.net', lid: '123456789012345@lid' });
ok(keys.has('254712345678'), 'bot digits');
ok(keys.has('254712345678@s.whatsapp.net'), 'bot bare jid');
ok(keys.has('123456789012345@lid'), 'bot lid');

ok(textMentionsKiki('hey @Kiki help'), 'at-kiki');
ok(textMentionsKiki('Kiki, what do you think?'), 'name mention');
ok(textMentionsKiki('kiki'), 'bare kiki');
ok(!textMentionsKiki('kikimora said hi'), 'no false substring');
ok(!textMentionsKiki('just chatting'), 'no mention');

const inner = (m) => m.message || {};
const textOf = (m) => m.message?.conversation || m.message?.extendedTextMessage?.text || '';

ok(groupAddressesKiki({
  message: {
    extendedTextMessage: {
      text: 'yo',
      contextInfo: { mentionedJid: ['254712345678@s.whatsapp.net'] },
    },
  },
}, inner, textOf, keys), 'mentionedJid hits bot');

ok(groupAddressesKiki({
  message: {
    extendedTextMessage: {
      text: 'ok',
      contextInfo: {
        participant: '254712345678:12@s.whatsapp.net',
        quotedMessage: { conversation: 'hi' },
      },
    },
  },
}, inner, textOf, keys), 'reply to bot');

ok(!groupAddressesKiki({
  message: { conversation: 'lunch plans?' },
}, inner, textOf, keys), 'plain group chat ignored');

ok(groupAddressesKiki({
  message: { conversation: 'Kiki please summarize' },
}, inner, textOf, keys), 'name-only mention');

if (process.exitCode) process.exit(1);
console.log('all group-gate tests passed');
