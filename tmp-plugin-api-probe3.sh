#!/bin/bash
set -euo pipefail
python3 <<'PY'
import sys
sys.path.insert(0, '/srv/kiki2/.hermes/hermes-agent')
from toolsets import CLIENT_SURFACE_TOOLSETS, TOOLSET_SESSION_PLATFORMS
print('CLIENT_SURFACE', sorted(CLIENT_SURFACE_TOOLSETS))
print('TOOLSET_SESSION_PLATFORMS', TOOLSET_SESSION_PLATFORMS)
import tools.tool_search as ts
print('DIRECT', sorted(getattr(ts, '_DIRECT_SURFACE_TOOLSETS', frozenset())))
# defaults tool_search
from hermes_cli.config_defaults import DEFAULT_CONFIG
print('tool_search default', DEFAULT_CONFIG.get('tools',{}).get('tool_search'))
PY
# how plugin toolset name gets into platform tools
grep -n '_DIRECT_SURFACE\|CLIENT_SURFACE\|provides_tools\|plugin.*toolset' /srv/kiki2/.hermes/hermes-agent/toolsets.py | head -40
grep -n 'provides_tools\|plugin_toolset\|enabled_toolsets' /srv/kiki2/.hermes/hermes-agent/hermes_cli/tools_config.py | head -40
