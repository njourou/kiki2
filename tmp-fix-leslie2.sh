#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -At -c "SELECT prompt_text FROM legacy_groups WHERE slug='leslie2'" > /tmp/leslie2-prompt.txt
python3 - <<'PY'
from pathlib import Path
import re, subprocess, os, pwd, grp
p = Path('/tmp/leslie2-prompt.txt').read_text(encoding='utf-8')
print('--- before snippet ---')
for i, line in enumerate(p.splitlines()):
    if 'Every' in line or 'message' in line.lower() or '@-tags' in line:
        print(f'{i}: {line!r}')
new = (
    "You only see messages when someone @-tags, names, or replies to you — "
    "answer that prompt."
)
p2 = re.sub(r"Every message here is meant for you, so answer it\.", new, p, flags=re.I)
# also catch close variants
p2 = re.sub(r"Every message[^.]*\.", new, p2, count=1) if 'Every message' in p2 else p2
if p2 == p:
    # force remove leftover Every message lines
    lines = []
    for line in p2.splitlines():
        if re.search(r'Every message', line, re.I):
            if new not in line:
                lines.append(new if '@-tags' not in '\n'.join(lines) else '')
            else:
                lines.append(line)
        else:
            lines.append(line)
    p2 = '\n'.join(x for x in lines if x is not None)
db = subprocess.check_output(
    "grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '\"' | tr -d \"'\"",
    shell=True, text=True,
).strip()
sql = Path('/tmp/leslie2.sql')
sql.write_text("UPDATE legacy_groups SET prompt_text = $prompt$"+p2.rstrip('\n')+"$prompt$ WHERE slug = 'leslie2';\n", encoding='utf-8')
subprocess.check_call(['psql', db, '-v', 'ON_ERROR_STOP=1', '-f', str(sql)])
ws = Path('/srv/kiki2/workspaces/g_leslie2/docs/GROUP_PROMPT.md')
ws.write_text(p2 if p2.endswith('\n') else p2+'\n', encoding='utf-8')
uid = pwd.getpwnam('kiki2').pw_uid
gid = grp.getgrnam('kiki2').gr_gid
os.chown(ws, uid, gid)
os.chmod(ws, 0o640)
print('--- after Every? ---', 'Every message' in p2)
print('--- after @-tags? ---', '@-tags' in p2)
PY
psql "$DBURL" -c "SELECT slug, position('Every message' in prompt_text) > 0 AS every_msg, position('@-tags' in prompt_text) > 0 AS mention_cue FROM legacy_groups WHERE slug='leslie2';"
rm -f /tmp/leslie2-prompt.txt /tmp/leslie2.sql /tmp/tmp-fix-leslie2.sh
echo OK
