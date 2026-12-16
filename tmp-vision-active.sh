#!/bin/bash
set -euo pipefail
python3 <<'PY'
import re
text = open("/srv/kiki2/.hermes/config.yaml", encoding="utf-8", errors="replace").read().splitlines()
print("=== active model/provider lines (first 150 non-comment) ===")
n = 0
for i, l in enumerate(text, 1):
    s = l.strip()
    if not s or s.startswith("#"):
        continue
    if re.search(r"model|provider|base_url|api", s, re.I) and i < 200:
        print(f"{i}:{l}")
        n += 1
print("=== active auxiliary/vision lines ===")
for i, l in enumerate(text, 1):
    s = l.strip()
    if not s or s.startswith("#"):
        continue
    if re.search(r"auxiliary|vision", s, re.I):
        print(f"{i}:{l}")
PY
echo "=== openrouter in env? ==="
grep -E 'OPENROUTER|VISION|AUX' /srv/kiki2/secrets/kiki2.env | sed 's/=.*/=***/' || echo none
echo "=== hermes tool enablement ==="
grep -nE '^[ ]*platform_toolsets|^[ ]*telegram:|^[ ]*vision' /srv/kiki2/.hermes/config.yaml | head -40
