#!/bin/bash
set -euo pipefail
cd /srv/kiki2/.hermes/hermes-agent
echo "=== dirs ==="
ls
echo "=== grep client/request tools ==="
grep -RIn --include='*.py' -E 'client_tools|request_tools|openai_tools|incoming_tools|tools_from|req\[.tools|body\.get\(.tools|provided.tools|passthrough' \
  gateway agent api server run_agent.py 2>/dev/null | head -60 || true
echo "=== grep chat completions tools merge ==="
grep -RIn --include='*.py' -E 'tool_search activated|assemble_tools|classify_tools|platform_toolsets' \
  . 2>/dev/null | grep -vE 'node_modules|tests/|__pycache__|locales/' | head -40
echo "=== config tool_search keys in yaml comments/defaults ==="
grep -n 'tool_search' /srv/kiki2/.hermes/config.yaml | head -30
grep -RIn --include='*.yaml' --include='*.py' 'tool_search:' /srv/kiki2/.hermes/hermes-agent -g '!node_modules' -g '!tests' 2>/dev/null | head -30
