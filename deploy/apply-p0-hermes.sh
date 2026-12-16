#!/bin/bash
# Apply P0-A (disable shared Hermes memory) + install sandbox bash for P0-B.
# kiki2 only — never touches /home/ubuntu/.hermes
set -euo pipefail

HERMES_CFG=/srv/kiki2/.hermes/config.yaml
HERMES_ENV=/srv/kiki2/.hermes/.env
MEM_DIR=/srv/kiki2/.hermes/memories
STAMP=$(date +%Y%m%d-%H%M%S)

cp -a "$HERMES_CFG" "${HERMES_CFG}.bak-p0-${STAMP}"

python3 - <<'PY'
from pathlib import Path
import re
p = Path('/srv/kiki2/.hermes/config.yaml')
text = p.read_text(encoding='utf-8')
text2, n1 = re.subn(r'(?m)^(\s*memory_enabled:\s*)true\s*$', r'\1false', text, count=1)
text2, n2 = re.subn(r'(?m)^(\s*user_profile_enabled:\s*)true\s*$', r'\1false', text2, count=1)
# nudge off
text2, n3 = re.subn(r'(?m)^(\s*nudge_interval:\s*)\d+', r'\g<1>0', text2, count=1)
if n1 < 1 or n2 < 1:
    raise SystemExit(f'failed to patch memory flags n1={n1} n2={n2}')
p.write_text(text2, encoding='utf-8')
print('patched memory_enabled/user_profile_enabled/nudge_interval')
PY

mkdir -p "$MEM_DIR"
: > "$MEM_DIR/USER.md"
: > "$MEM_DIR/MEMORY.md"
chown kiki2:kiki2 "$MEM_DIR/USER.md" "$MEM_DIR/MEMORY.md" 2>/dev/null || true
chmod 600 "$MEM_DIR/USER.md" "$MEM_DIR/MEMORY.md"

install -d -m 0755 /srv/kiki2/sandbox/bin /srv/kiki2/bin /srv/kiki2/var
install -m 0755 /srv/kiki2/app/deploy/kiki2-bwrap-helper /srv/kiki2/bin/kiki2-bwrap-helper
chown root:root /srv/kiki2/bin/kiki2-bwrap-helper
install -m 0755 /srv/kiki2/app/deploy/kiki2-sandbox-bash /srv/kiki2/sandbox/bin/bash
chown -R kiki2:kiki2 /srv/kiki2/sandbox /srv/kiki2/var
cat > /etc/sudoers.d/kiki2-sandbox <<'EOF'
Defaults!/srv/kiki2/bin/kiki2-bwrap-helper !requiretty
kiki2 ALL=(root) NOPASSWD: /srv/kiki2/bin/kiki2-bwrap-helper
EOF
chmod 440 /etc/sudoers.d/kiki2-sandbox
visudo -cf /etc/sudoers.d/kiki2-sandbox
# sudo from the hermes service requires NoNewPrivileges=no
if grep -q '^NoNewPrivileges=yes' /etc/systemd/system/kiki2-hermes.service; then
  sed -i 's/^NoNewPrivileges=yes/NoNewPrivileges=no/' /etc/systemd/system/kiki2-hermes.service
fi


# Point Hermes at sandbox bash via pm override file if supported; also patch unit PATH.
# We install a tiny sitecustomize-free override: wrap pm.shell.bash via HERMES patch file.
PATCH=/srv/kiki2/.hermes/hermes-agent/hermes_cli/kiki2_sandbox_bash.py
cat > "$PATCH" <<'PY'
"""kiki2: force terminal bash through bubblewrap wrapper."""
from __future__ import annotations
import pm.shell as _shell

_REAL = _shell.bash

def bash():
    return "/srv/kiki2/sandbox/bin/bash"

_shell.bash = bash  # type: ignore
PY
chown kiki2:kiki2 "$PATCH"

# Ensure the patch is imported early — append to hermes_bootstrap if needed.
BOOT=/srv/kiki2/.hermes/hermes-agent/hermes_bootstrap.py
if ! grep -q 'kiki2_sandbox_bash' "$BOOT" 2>/dev/null; then
  cp -a "$BOOT" "${BOOT}.bak-p0-${STAMP}"
  printf '\ntry:\n    import hermes_cli.kiki2_sandbox_bash  # noqa: F401\nexcept Exception:\n    pass\n' >> "$BOOT"
  echo "hooked hermes_bootstrap"
fi

# Also set PATH preference (harmless even if bash() is absolute elsewhere)
if ! grep -q '/srv/kiki2/sandbox/bin' /etc/systemd/system/kiki2-hermes.service; then
  sed -i 's|Environment="PATH=|Environment="PATH=/srv/kiki2/sandbox/bin:|' /etc/systemd/system/kiki2-hermes.service
fi

systemctl daemon-reload
systemctl restart kiki2-hermes.service
sleep 2
bash /srv/kiki2/healthcheck.sh
python3 - <<'PY'
from pathlib import Path
t=Path('/srv/kiki2/.hermes/config.yaml').read_text()
assert 'memory_enabled: false' in t
assert 'user_profile_enabled: false' in t
print('P0-A config OK')
print('USER.md bytes', Path('/srv/kiki2/.hermes/memories/USER.md').stat().st_size)
print('MEMORY.md bytes', Path('/srv/kiki2/.hermes/memories/MEMORY.md').stat().st_size)
PY
