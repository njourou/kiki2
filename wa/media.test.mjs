// Unit-style checks for media.mjs. Run: node media.test.mjs   (uses a temp root, no network)
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import assert from 'node:assert/strict';
import {
  extractMarkers, resolveOne, planOutbound, saveInbound, describeInboundAttachment,
  MAX_BYTES,
} from './media.mjs';

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'k2media-'));
const A = '254799000401', B = '254799000402';
const wa = path.join(root, 'u_' + A), wb = path.join(root, 'u_' + B);
fs.mkdirSync(path.join(wa, 'docs'), { recursive: true });
fs.mkdirSync(path.join(wb, 'docs'), { recursive: true });
const pdf = Buffer.concat([Buffer.from('%PDF-1.4\n'), Buffer.alloc(100, 32)]);
const png = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), Buffer.alloc(50)]);
fs.writeFileSync(path.join(wa, 'docs/cv.pdf'), pdf);
fs.writeFileSync(path.join(wa, 'docs/pic.png'), png);
fs.writeFileSync(path.join(wb, 'docs/secret.pdf'), pdf);
fs.writeFileSync(path.join(wa, 'docs/fake.pdf'), 'not a pdf');
fs.writeFileSync(path.join(wa, 'docs/script.sh'), 'echo hi');
fs.writeFileSync(path.join(wa, 'docs/empty.pdf'), '');
fs.symlinkSync(path.join(wb, 'docs/secret.pdf'), path.join(wa, 'docs/link.pdf'));
fs.symlinkSync(path.join(wb, 'docs'), path.join(wa, 'bdir'));
fs.symlinkSync(path.join(wa, 'docs/cv.pdf'), path.join(wa, 'docs/inner_link.pdf'));
fs.linkSync(path.join(wb, 'docs/secret.pdf'), path.join(wa, 'docs/hard.pdf'));
const big = path.join(wa, 'docs/big.pdf');
fs.writeFileSync(big, Buffer.concat([Buffer.from('%PDF-'), Buffer.alloc(MAX_BYTES)]));

let n = 0; const ok = (c, m) => { assert.ok(c, m); n++; console.log('PASS', m); };

// marker parsing
let e = extractMarkers('Here is your CV.\nMEDIA:/workspace/docs/cv.pdf\nShout if you need changes.');
ok(e.paths[0] === '/workspace/docs/cv.pdf' && !e.visible.includes('MEDIA'), 'marker extracted and stripped');
e = extractMarkers('Done `MEDIA:/workspace/docs/pic.png` and **MEDIA: /workspace/docs/cv.pdf**.');
ok(e.paths.length === 2 && !e.visible.includes('MEDIA'), 'inline/backtick/bold markers');
e = extractMarkers('MEDIA:/srv/kiki2/workspaces/u_' + B + '/docs/secret.pdf');
ok(e.paths.length === 0 && e.visible === '', 'non-/workspace marker ignored and stripped');

// resolution
ok(resolveOne(A, '/workspace/docs/cv.pdf', root).ok, 'own pdf resolves');
ok(resolveOne(A, '/workspace/docs/pic.png', root).file.kind === 'image', 'own png -> image');
ok(resolveOne(A, '/workspace/docs/secret.pdf', root).reason === 'not_found', "A cannot name B's file (maps to A's workspace)");
ok(resolveOne(B, '/workspace/docs/cv.pdf', root).reason === 'not_found', "B cannot get A's cv");
ok(resolveOne(A, '/workspace/../u_' + B + '/docs/secret.pdf', root).reason === 'traversal', 'dot-dot traversal rejected');
ok(resolveOne(A, '/workspace/docs/../../u_' + B + '/docs/secret.pdf', root).reason === 'traversal', 'nested traversal rejected');
ok(resolveOne(A, '/workspace/docs/link.pdf', root).reason === 'symlink', 'symlink to other workspace rejected');
ok(resolveOne(A, '/workspace/bdir/secret.pdf', root).reason === 'symlink', 'symlinked dir rejected');
ok(resolveOne(A, '/workspace/docs/inner_link.pdf', root).reason === 'symlink', 'even inner symlink rejected');
ok(resolveOne(A, '/workspace/docs/hard.pdf', root).reason === 'hardlink', 'hardlink to other file rejected');
ok(resolveOne(A, '/workspace/docs/fake.pdf', root).reason === 'content_mismatch', 'fake pdf (bad magic) rejected');
ok(resolveOne(A, '/workspace/docs/script.sh', root).reason === 'type_not_allowed', 'disallowed type rejected');
ok(resolveOne(A, '/workspace/docs/empty.pdf', root).reason === 'empty', 'empty file rejected');
ok(resolveOne(A, '/workspace/docs/big.pdf', root).reason === 'too_large', '>16MB rejected');
ok(resolveOne(A, '/etc/passwd', root).reason === 'not_workspace_path', 'absolute host path rejected');
ok(resolveOne('+abc', '/workspace/docs/cv.pdf', root).reason === 'bad_recipient', 'bad recipient rejected');
ok(resolveOne('254799000499', '/workspace/docs/cv.pdf', root).reason === 'no_workspace', 'unknown user rejected');
ok(resolveOne(A, '/workspace/docs', root).reason === 'type_not_allowed', 'directory rejected');

// full plan
const plan = planOutbound('+' + A, 'Your files:\nMEDIA:/workspace/docs/cv.pdf\nMEDIA:/workspace/docs/link.pdf\nMEDIA:/workspace/docs/pic.png\nMEDIA:/workspace/docs/fake.pdf', root);
ok(plan.files.length === 2 && plan.rejected.length === 2 && plan.visible === 'Your files:', 'plan: 2 sent, 2 rejected, text clean');
const plan2 = planOutbound('+' + A, 'a MEDIA:/workspace/docs/cv.pdf b MEDIA:/workspace/docs/pic.png c MEDIA:/workspace/docs/cv.pdf d MEDIA:/workspace/docs/pic.png', root);
ok(plan2.files.length === 2, 'duplicates collapsed');

// inbound: save into sender inbox only
const saved = saveInbound(A, png, { mime: 'image/png', fileName: 'poster.png' }, root);
ok(saved.ok && saved.wsPath.startsWith('/workspace/inbox/') && saved.wsPath.endsWith('.png'), 'inbound png saved to sender inbox');
ok(fs.existsSync(saved.absPath), 'inbound file exists on disk');
ok(resolveOne(A, saved.wsPath, root).ok, 'sender can MEDIA: their own inbox file outbound');
ok(resolveOne(B, saved.wsPath, root).reason === 'not_found', "other user cannot resolve A's inbox path (maps to B)");
const cross = saveInbound(A, pdf, { mime: 'application/pdf', fileName: 'x.pdf' }, root);
ok(cross.ok, 'inbound pdf saved');
const toB = saveInbound(B, png, { mime: 'image/png', fileName: 'b.png' }, root);
ok(toB.ok && toB.wsPath.includes('/workspace/inbox/'), 'B gets own inbox path');
ok(!toB.absPath.includes('u_' + A), "B's file is not under A's workspace");
const badType = saveInbound(A, Buffer.from('#!/bin/sh\n'), { mime: 'application/x-sh', fileName: 'x.sh' }, root);
ok(badType.reason === 'type_not_allowed', 'inbound rejects unknown type');
const body = describeInboundAttachment('image', saved.wsPath, 'make a poster from this');
ok(body.includes(saved.wsPath) && body.includes('make a poster') && body.includes('vision_analyze'), 'describe keeps caption + path + vision cue');

fs.rmSync(root, { recursive: true, force: true });
console.log(`ALL ${n} CHECKS PASSED`);
