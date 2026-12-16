#!/bin/bash
set -euo pipefail

PLUGIN_SRC=/tmp/kiki2-phyll-plugin
PLUGIN_DST=/srv/kiki2/.hermes/plugins/kiki2-phyll
CFG=/srv/kiki2/.hermes/config.yaml
CFG_BAK=/srv/kiki2/.hermes/config.yaml.bak-phyll-$(date +%Y%m%d%H%M%S)

echo "=== install plugin ==="
rm -rf "$PLUGIN_DST"
mkdir -p "$PLUGIN_DST"
install -m 0644 -o kiki2 -g kiki2 "$PLUGIN_SRC/plugin.yaml" "$PLUGIN_DST/plugin.yaml"
install -m 0644 -o kiki2 -g kiki2 "$PLUGIN_SRC/__init__.py" "$PLUGIN_DST/__init__.py"
install -m 0644 -o kiki2 -g kiki2 "$PLUGIN_SRC/tools.py" "$PLUGIN_DST/tools.py"
chown -R kiki2:kiki2 "$PLUGIN_DST"
ls -la "$PLUGIN_DST"

echo "=== patch config.yaml ==="
cp -a "$CFG" "$CFG_BAK"
python3 <<'PY'
from pathlib import Path
import re
p = Path('/srv/kiki2/.hermes/config.yaml')
text = p.read_text(encoding='utf-8')

# 1) plugins.enabled add kiki2-phyll
if 'kiki2-phyll' not in text:
    text2, n = re.subn(
        r'(plugins:\s*\n\s*enabled:\s*\n(?:\s*-\s+[^\n]+\n)+)',
        lambda m: m.group(1) + '    - kiki2-phyll\n' if 'kiki2-phyll' not in m.group(1) else m.group(1),
        text,
        count=1,
    )
    if n != 1:
        raise SystemExit('failed to insert plugins.enabled kiki2-phyll')
    text = text2

# 2) platform_toolsets.api_server include kiki2-phyll
m = re.search(r'(?m)^platform_toolsets:\n(?:[ \t]+[^\n]*\n)*', text)
if not m:
    raise SystemExit('platform_toolsets block not found')
block = m.group(0)
if 'kiki2-phyll' not in block:
    block2, n = re.subn(
        r'(api_server:\s*\[)([^\]]*)(\])',
        lambda mm: mm.group(1) + mm.group(2).rstrip() + (', ' if mm.group(2).strip() else '') + 'kiki2-phyll' + mm.group(3),
        block,
        count=1,
    )
    if n != 1:
        raise SystemExit('failed to patch api_server toolsets')
    text = text[:m.start()] + block2 + text[m.end():]

# 3) tools.tool_search.enabled: false — keep Phyll plugin tools always visible
# (plugin toolsets are deferred by default; api_server surface is small so eager is fine)
if re.search(r'(?m)^tools:\s*$', text):
    # ensure tool_search.enabled false inside tools
    if 'tool_search:' in text:
        text, _ = re.subn(
            r'(?m)^([ \t]*tool_search:\s*\n(?:[ \t]+[^\n]*\n)*)',
            '  tool_search:\n    enabled: false\n',
            text,
            count=1,
        )
    else:
        text, n = re.subn(
            r'(?m)^(tools:\s*\n)',
            r'\1  tool_search:\n    enabled: false\n',
            text,
            count=1,
        )
        if n != 1:
            raise SystemExit('failed to insert tools.tool_search')
else:
    # append tools section at end
    if not text.endswith('\n'):
        text += '\n'
    text += '\n# kiki2-phyll: keep plugin tools eager on the small api_server surface\ntools:\n  tool_search:\n    enabled: false\n'

p.write_text(text, encoding='utf-8')
print('config patched; backup', '/srv/kiki2/.hermes/config.yaml.bak-phyll-*')
# show relevant bits
for line in p.read_text(encoding='utf-8').splitlines():
    if 'kiki2-phyll' in line or 'tool_search' in line or line.strip().startswith('enabled:') or 'api_server:' in line:
        if 'memory_enabled' in line or 'user_profile' in line:
            continue
        print('CFG:', line)
PY

echo "=== unit smoke handlers ==="
sudo -u kiki2 env HOME=/srv/kiki2 HERMES_HOME=/srv/kiki2/.hermes \
  COMPOSIO_USER_DATA=/srv/kiki2/secrets/composio_user_data.json \
  PHYLL_LIVE=1 \
  PHYLL_ADMIN_API_URL="$(grep ^PHYLL_ADMIN_API_URL= /srv/kiki2/secrets/kiki2.env | cut -d= -f2-)" \
  PHYLL_ADMIN_TOKEN="$(grep ^PHYLL_ADMIN_TOKEN= /srv/kiki2/secrets/kiki2.env | cut -d= -f2-)" \
  python3 <<'PY'
import sys
sys.path.insert(0, '/srv/kiki2/.hermes/plugins/kiki2-phyll')
import tools as t
print(t.handle_connection_status({}, session_id='kiki2-u_254725548525'))
print('deny=', t._guarded(t.handle_connection_status)({}, session_id='kiki2-u_other')[:120])
PY

echo "=== restart hermes ==="
systemctl restart kiki2-hermes
sleep 4
systemctl is-active kiki2-hermes

echo "=== clear Phyll hermes session cache bits ==="
# Drop agent session files / request dumps for Phyll so history poison is weaker.
# Message DB history still exists; worker scrub + new tools should dominate.
rm -f /srv/kiki2/.hermes/sessions/*254725548525* 2>/dev/null || true
# Also try sqlite session wipe if present
python3 <<'PY'
import sqlite3
from pathlib import Path
db = Path('/srv/kiki2/.hermes/state.db')
if not db.exists():
    print('no state.db')
else:
    con = sqlite3.connect(str(db))
    cur = con.cursor()
    tables = [r[0] for r in cur.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall()]
    print('tables', tables)
    sid = 'kiki2-u_254725548525'
    for tname in tables:
        cols = [r[1] for r in cur.execute(f'PRAGMA table_info({tname})').fetchall()]
        if any(c in cols for c in ('session_id','session_key','chat_id')):
            print('candidate', tname, cols)
    # best-effort deletes
    for sql in [
        "DELETE FROM messages WHERE session_id LIKE ?",
        "DELETE FROM sessions WHERE id LIKE ? OR session_id LIKE ?",
        "DELETE FROM conversation_history WHERE session_id LIKE ?",
    ]:
        try:
            cur.execute(sql.replace('LIKE ?', "LIKE '%' || ? || '%'"), (sid,) if sql.count('?')==1 else (sid, sid))
            print('ran', sql, 'rowcount', cur.rowcount)
        except Exception as e:
            pass
    con.commit()
    con.close()
    print('state.db cleanup done')
PY

echo "=== GET /v1/toolsets ==="
curl -sS http://127.0.0.1:19642/v1/toolsets | python3 -c 'import sys,json; d=json.load(sys.stdin);
items=d if isinstance(d,list) else d.get("toolsets") or d.get("data") or d
print(type(d), type(items))
if isinstance(items, list):
  for it in items:
    name=it.get("name") if isinstance(it,dict) else it
    if name and ("phyll" in str(name).lower() or name in ("terminal","skills","kiki2-phyll")):
      print(it)
else:
  print(str(d)[:800])'

echo "=== hermes log plugin load ==="
sleep 2
grep -i 'kiki2-phyll\|phyll_connection\|registered tool' /srv/kiki2/.hermes/logs/agent.log | tail -30 || true
grep -i 'kiki2-phyll\|phyll_' /srv/kiki2/.hermes/logs/errors.log | tail -20 || true
journalctl -u kiki2-hermes --since '2 minutes ago' --no-pager | grep -iE 'kiki2-phyll|error|plugin' | tail -40 || true
echo OK
