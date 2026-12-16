#!/usr/bin/env python3
from pathlib import Path

p = Path("/srv/kiki2/app/internal/job/pipeline.go")
text = p.read_text()
old = text
text = text.replace('\t"github.com/njourou/kiki2/internal/relayflow"\n', "")

start = text.find("\tif relayflow.LooksLikeTextIntent(combined) {")
if start != -1:
    end = text.find("\tsys += \"\\n## Workspace\\n", start)
    if end == -1:
        raise SystemExit("workspace marker missing")
    text = text[:start] + text[end:]

start = text.find(
    "\t// Model owns the reply; if it forgot to queue a draft on a clear text-intent, do it now."
)
if start != -1:
    end = text.find("\treturn finish(reply, cancelled)", start)
    if end == -1:
        raise SystemExit("finish marker missing")
    text = text[:start] + text[end:]

if "relayflow" in text:
    raise SystemExit("relayflow still present:\n" + "\n".join(
        f"{i+1}: {ln}" for i, ln in enumerate(text.splitlines()) if "relayflow" in ln
    ))

p.write_text(text)
print("patched", p, "delta_bytes", len(old) - len(text))
