#!/bin/bash
# Harden kiki2 Hermes isolation. Never touches /home/ubuntu/.hermes or amani.
set -euo pipefail

HERMES_CFG=/srv/kiki2/.hermes/config.yaml
STAMP=$(date +%Y%m%d-%H%M%S)
cp -a "$HERMES_CFG" "${HERMES_CFG}.bak-iso-${STAMP}"

python3 - <<'PY'
from pathlib import Path
import re
p = Path('/srv/kiki2/.hermes/config.yaml')
text = p.read_text(encoding='utf-8')

def sub1(pattern, repl, label):
    global text
    text2, n = re.subn(pattern, repl, text, count=1, flags=re.M)
    if n < 1:
        raise SystemExit(f'failed to patch {label}')
    text = text2
    print('patched', label)

sub1(r'^(  max_turns:\s*)\d+\s*$', r'\g<1>30', 'max_turns->30')
sub1(r'^(  memory_enabled:\s*)\w+\s*$', r'\g<1>false', 'memory_enabled')
sub1(r'^(  user_profile_enabled:\s*)\w+\s*$', r'\g<1>false', 'user_profile_enabled')

disabled = '  disabled_toolsets: [session_search, memory, file, code_execution, browser, delegation, cronjob, computer_use]'
if re.search(r'(?m)^  disabled_toolsets:', text):
    text, n = re.subn(r'(?m)^  disabled_toolsets:.*$', disabled, text, count=1)
    print('patched disabled_toolsets replace', n)
else:
    text, n = re.subn(r'(?m)^(agent:\s*\n)', r'\1' + disabled + '\n', text, count=1)
    print('patched disabled_toolsets insert', n)

api_row = '  api_server: [terminal, web, todo, skills, clarify]'
if re.search(r'(?m)^  api_server:', text):
    text, n = re.subn(r'(?m)^  api_server:.*$', api_row, text, count=1)
    print('patched api_server replace', n)
else:
    text, n = re.subn(r'(?m)^(platform_toolsets:\s*\n)', r'\1' + api_row + '\n', text, count=1)
    print('patched api_server insert', n)

p.write_text(text, encoding='utf-8')
print('config written')
PY

UNIT=/etc/systemd/system/kiki2-hermes.service
cp -a "$UNIT" "${UNIT}.bak-iso-${STAMP}"

install -d -m 0755 /srv/kiki2/sandbox/bin /srv/kiki2/bin /srv/kiki2/var
install -m 0755 /srv/kiki2/app/bin/kiki2-sandboxd /srv/kiki2/bin/kiki2-sandboxd
chown root:root /srv/kiki2/bin/kiki2-sandboxd
install -m 0755 /srv/kiki2/app/deploy/kiki2-sandbox-bash /srv/kiki2/sandbox/bin/bash
chown kiki2:kiki2 /srv/kiki2/sandbox/bin/bash
install -m 0644 /srv/kiki2/app/deploy/kiki2-sandboxd.service /etc/systemd/system/kiki2-sandboxd.service

# No sudo back door.
rm -f /etc/sudoers.d/kiki2-sandbox
sed -i 's/^NoNewPrivileges=no/NoNewPrivileges=yes/' "$UNIT"
grep -q '^NoNewPrivileges=' "$UNIT" || echo 'NoNewPrivileges=yes' >> "$UNIT"
if ! grep -q '/srv/kiki2/sandbox/bin' "$UNIT"; then
  sed -i 's|Environment="PATH=|Environment="PATH=/srv/kiki2/sandbox/bin:|' "$UNIT"
fi

# Secrets + tree: never world-writable / world-traversable.
chown root:kiki2 /srv/kiki2/secrets 2>/dev/null || true
chmod 750 /srv/kiki2/secrets 2>/dev/null || true
if [ -f /srv/kiki2/secrets/kiki2.env ]; then
  chown root:kiki2 /srv/kiki2/secrets/kiki2.env
  chmod 640 /srv/kiki2/secrets/kiki2.env
fi
chown kiki2:kiki2 /srv/kiki2
chmod 750 /srv/kiki2
mkdir -p /srv/kiki2/workspaces
chown kiki2:kiki2 /srv/kiki2/workspaces
chmod 750 /srv/kiki2/workspaces

# Lock shared Hermes skill *content* (read-only), but keep runtime metadata writable
# (.locks, .usage.json, curator state) so Hermes can run without PermissionError.
lock_skills_tree() {
  local root="$1"
  [ -d "$root" ] || return 0
  chown -R root:kiki2 "$root"
  find "$root" -type d -exec chmod 755 {} \;
  find "$root" -type f -exec chmod 644 {} \;
  chmod -R a-w "$root"
  chmod -R u+rX,g+rX "$root"
  # Writable runtime dirs/files for the hermes user.
  mkdir -p "$root/.locks"
  chown -R kiki2:kiki2 "$root/.locks"
  chmod 775 "$root/.locks"
  find "$root/.locks" -type f -exec chown kiki2:kiki2 {} \;
  find "$root/.locks" -type f -exec chmod 664 {} \;
  for f in .usage.json .usage.json.lock .curator_state .curator_ledger.jsonl .bundled_manifest; do
    if [ -e "$root/$f" ]; then
      chown kiki2:kiki2 "$root/$f"
      chmod 664 "$root/$f"
    fi
  done
}
lock_skills_tree /srv/kiki2/.hermes/skills
lock_skills_tree /srv/kiki2/.hermes/hermes-agent/skills

systemctl daemon-reload
systemctl enable --now kiki2-sandboxd
systemctl stop kiki2-hermes
sleep 1
rm -f /srv/kiki2/.hermes/state.db /srv/kiki2/.hermes/state.db-wal /srv/kiki2/.hermes/state.db-shm
mkdir -p /srv/kiki2/.hermes/sessions /srv/kiki2/.hermes/memories
printf '%s\n' '{}' > /srv/kiki2/.hermes/sessions/sessions.json
: > /srv/kiki2/.hermes/memories/USER.md
: > /srv/kiki2/.hermes/memories/MEMORY.md
chown -R kiki2:kiki2 /srv/kiki2/.hermes/sessions /srv/kiki2/.hermes/memories

systemctl start kiki2-hermes
sleep 3
systemctl is-active kiki2-sandboxd kiki2-hermes

# Probe: no chmod widen, symlink to secrets must NOT become writable, library writable, not root.
rm -rf /srv/kiki2/workspaces/u_sandtest
install -d -o kiki2 -g kiki2 -m 0750 /srv/kiki2/workspaces/u_sandtest
install -d -o kiki2 -g kiki2 -m 0750 /srv/kiki2/workspaces/u_sandtest/library
# Host path outside the chroot mounts (not /tmp — that is a sandbox tmpfs).
echo safe >/root/kiki2_probe_target
chmod 600 /root/kiki2_probe_target
chown root:root /root/kiki2_probe_target
ln -sfn /root/kiki2_probe_target /srv/kiki2/workspaces/u_sandtest/escape_probe
ln -sfn /srv/kiki2/secrets /srv/kiki2/workspaces/u_sandtest/escape_secrets
# Per-session workspace pointer (parallel-safe); no shared active_workspace.
install -d -o kiki2 -g kiki2 -m 0750 /srv/kiki2/var/session-ws
printf '%s\n' /srv/kiki2/workspaces/u_sandtest > /srv/kiki2/var/session-ws/kiki2-u_sandtest
chown kiki2:kiki2 /srv/kiki2/var/session-ws/kiki2-u_sandtest
chmod 600 /srv/kiki2/var/session-ws/kiki2-u_sandtest

BEFORE=$(stat -c '%a %Y' /root/kiki2_probe_target)
BEFORE_BODY=$(cat /root/kiki2_probe_target)
echo '=== sandbox probe ==='
PROBE_OUT=$(systemd-run --uid=kiki2 --property=NoNewPrivileges=yes \
  --setenv=HERMES_SESSION_ID=kiki2-u_sandtest --wait --pipe \
  /srv/kiki2/sandbox/bin/bash -c '
    id
    echo hi>/workspace/t.txt && echo WRITE_OK
    echo lib>/workspace/library/x.sh && echo LIBRARY_OK
    # absolute symlink to unmounted host path must not write host file
    echo pwned>/workspace/escape_probe 2>/dev/null && echo PROBE_WRITE || echo PROBE_BLOCKED
    cat /workspace/escape_secrets/kiki2.env >/dev/null 2>&1 && echo SECRETS_LEAK || echo SECRETS_BLOCKED
    python3 -c "import socket;socket.create_connection((\"127.0.0.1\",6379),1)" 2>/dev/null && echo REDIS_LEAK || echo REDIS_BLOCKED
  ' 2>&1) || true
echo "$PROBE_OUT" | tail -40
AFTER=$(stat -c '%a %Y' /root/kiki2_probe_target)
AFTER_BODY=$(cat /root/kiki2_probe_target)
echo "probe_target before=$BEFORE after=$AFTER"
[[ "$BEFORE" == "$AFTER" && "$BEFORE_BODY" == "$AFTER_BODY" ]] || { echo 'FAIL: helper touched host file via symlink'; exit 1; }
echo "$PROBE_OUT" | grep -q 'uid=0' && { echo 'FAIL: root inside sandbox'; exit 1; }
echo "$PROBE_OUT" | grep -q 'WRITE_OK' || { echo 'FAIL: workspace write'; exit 1; }
echo "$PROBE_OUT" | grep -q 'LIBRARY_OK' || { echo 'FAIL: library write'; exit 1; }
echo "$PROBE_OUT" | grep -q 'PROBE_BLOCKED' || { echo 'FAIL: symlink host write'; exit 1; }
echo "$PROBE_OUT" | grep -q 'SECRETS_BLOCKED' || { echo 'FAIL: secrets leak'; exit 1; }
echo "$PROBE_OUT" | grep -q 'REDIS_BLOCKED' || { echo 'FAIL: redis leak'; exit 1; }
# Host secrets mode must stay 640
SEC_MODE=$(stat -c '%a' /srv/kiki2/secrets/kiki2.env)
[[ "$SEC_MODE" == "640" ]] || { echo "FAIL: secrets mode is $SEC_MODE"; exit 1; }
# Workspaces not world-writable
WS_MODE=$(stat -c '%a' /srv/kiki2/workspaces)
[[ "$WS_MODE" == "750" ]] || { echo "FAIL: workspaces mode $WS_MODE"; exit 1; }
# Skill content not writable; locks dir must be writable for Hermes.
if [ -d /srv/kiki2/.hermes/skills ]; then
  if sudo -u kiki2 test -w /srv/kiki2/.hermes/skills/apple 2>/dev/null; then
    echo 'FAIL: skill content still writable by kiki2'; exit 1
  fi
  if ! sudo -u kiki2 test -w /srv/kiki2/.hermes/skills/.locks; then
    echo 'FAIL: skills .locks not writable by kiki2'; exit 1
  fi
  echo 'skills_readonly_ok'
fi
echo 'sandbox probe OK'
systemctl show kiki2-hermes -p NoNewPrivileges --no-pager
test ! -f /etc/sudoers.d/kiki2-sandbox
grep -E 'max_turns:|disabled_toolsets:' "$HERMES_CFG" | head -5
rm -f /root/kiki2_probe_target
