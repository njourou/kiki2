#!/bin/bash
set -euo pipefail
echo "=== worker tool / hermes lines ==="
journalctl -u kiki2-worker --since '12 hours ago' --no-pager 2>/dev/null | grep -iE 'phyll|tool|composio|run_action|MEMORY_OPS|blocked|confirm' | tail -80 || true
echo "=== hermes if any ==="
journalctl -u hermes* --since '12 hours ago' --no-pager 2>/dev/null | grep -iE 'phyll|tool|error' | tail -40 || true
ls /srv/kiki2/var/log 2>/dev/null | head
grep -RIn --include='*.log' -E 'phyll_run|connection_status|PHYLL_LIVE|not connected' /srv/kiki2/var /srv/kiki2/.hermes 2>/dev/null | grep -v cache | tail -30 || true
