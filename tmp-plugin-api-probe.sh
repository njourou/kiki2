#!/bin/bash
set -euo pipefail
python3 <<'PY'
from pathlib import Path

def show(path, needles, window=0):
    p = Path(path)
    lines = p.read_text(errors='ignore').splitlines()
    print(f'===== {path} =====')
    for i, l in enumerate(lines):
        if any(n in l for n in needles):
            lo = max(0, i - window)
            hi = min(len(lines), i + window + 1)
            for j in range(lo, hi):
                print(f'{j+1}:{lines[j][:200]}')
            print('---')

show('/srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py',
     ['register_tools', 'tools.py', 'provides_tools', 'user_plugins', 'plugins_dir'])
show('/srv/kiki2/.hermes/hermes-agent/tools/tool_search.py',
     ['is_deferrable', 'eager', 'defer', '_DEFAULT_DEFERRED', 'HERMES_CORE'])
show('/srv/kiki2/.hermes/hermes-agent/tools/registry.py',
     ['def dispatch', 'handler(', 'session_id', 'current_session'], window=2)

# find how handlers get session
for p in Path('/srv/kiki2/.hermes/hermes-agent/tools').glob('*.py'):
    t = p.read_text(errors='ignore')
    if 'get_current_session' in t or 'session_id' in t and 'handler' in t:
        if 'def ' in t:
            print('FILE', p)
            for i,l in enumerate(t.splitlines()):
                if 'session' in l.lower() and ('current' in l.lower() or 'context' in l.lower() or 'get_' in l):
                    print(f'  {i+1}:{l[:180]}')

# plugin.yaml schema for tools
show('/srv/kiki2/.hermes/hermes-agent/hermes_cli/plugin_validate.py',
     ['provides_tools', 'toolset', 'register_tools'])

# DEFAULT defer list
for p in Path('/srv/kiki2/.hermes/hermes-agent').rglob('*.py'):
    if 'node_modules' in str(p) or 'tests' in str(p):
        continue
    try:
        t = p.read_text(errors='ignore')
    except Exception:
        continue
    if 'DEFAULT_CONFIG' in t and 'tool_search' in t and 'defer' in t:
        idx = t.find('tool_search')
        print('DEFAULT HIT', p)
        print(t[idx:idx+800])
        break
PY
