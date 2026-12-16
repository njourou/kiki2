#!/usr/bin/env python3
"""Pull errands prompt + nearby literals from the live worker binary."""
from pathlib import Path

raw = Path("/srv/kiki2/bin/kiki2-worker").read_bytes()
# strings-like extraction
chunks = []
cur = bytearray()
for b in raw:
    if 32 <= b < 127:
        cur.append(b)
    else:
        if len(cur) >= 20:
            chunks.append(cur.decode("ascii", "ignore"))
        cur.clear()
if len(cur) >= 20:
    chunks.append(cur.decode("ascii", "ignore"))

needles = [
    "YOU CAN TEXT PEOPLE",
    "errandCapabilityFix",
    "ErrandsPromptSnippet",
    "only says they want to text someone",
    "DraftFromRequest",
    "send_whatsapp_file",
    "Pending WhatsApp reminders",
]
for n in needles:
    hits = [c for c in chunks if n in c]
    print(f"=== {n} hits={len(hits)} ===")
    for h in hits[:5]:
        print(h[:1200])
        print("---")
