#!/bin/bash
set -euo pipefail
python3 <<'PY'
from pathlib import Path
p = Path('/srv/kiki2/.hermes/hermes-agent/hermes_cli/config_defaults.py')
s = p.read_text()
i = s.find('tool_search')
print(s[i:i+500])
# DIRECT_SURFACE definition without importing tool_search
t = Path('/srv/kiki2/.hermes/hermes-agent/tools/tool_search.py').read_text()
j = t.find('_DIRECT_SURFACE')
print('---')
print(t[j:j+350])
PY
