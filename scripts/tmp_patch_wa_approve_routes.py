#!/usr/bin/env python3
from pathlib import Path

p = Path("/srv/kiki2/app/internal/gateway/server.go")
text = p.read_text()
needle = 'mux.HandleFunc("/dashboard/api/session/chat", s.handleDashboardSessionChat)\n'
extra = (
    'mux.HandleFunc("/dashboard/api/session/chat", s.handleDashboardSessionChat)\n'
    '\tmux.HandleFunc("/dashboard/api/session/wa-pending", s.handleDashboardWAPending)\n'
    '\tmux.HandleFunc("/dashboard/api/session/wa-approve", s.handleDashboardWAApprove)\n'
    '\tmux.HandleFunc("/dashboard/api/session/wa-discard", s.handleDashboardWADiscard)\n'
)
if "wa-pending" in text:
    print("routes already present")
else:
    if needle not in text:
        raise SystemExit("chat route not found")
    p.write_text(text.replace(needle, extra, 1))
    print("routes patched")

# install session + pending sources
src = Path("/tmp/kiki-ops-wa")
for name in ("dashboard_session.go", "ops_wa_pending.go"):
    (Path("/srv/kiki2/app/internal/gateway") / name).write_bytes((src / name).read_bytes())
    print("installed", name)
