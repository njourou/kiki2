#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
mkdir -p /tmp/group-prompts
psql "$DBURL" -At -c "SELECT slug FROM legacy_groups ORDER BY slug;" | while read -r slug; do
  [ -n "$slug" ] || continue
  psql "$DBURL" -At -c "SELECT prompt_text FROM legacy_groups WHERE slug='${slug}'" > "/tmp/group-prompts/${slug}.txt"
done

python3 - <<'PY'
from pathlib import Path
import re, subprocess, os, pwd, grp

db = subprocess.check_output(
    "grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '\"' | tr -d \"'\"",
    shell=True, text=True,
).strip()

old = re.compile(r"Every message here is meant for you, so answer it\.", re.I)
new = (
    "You only see messages when someone @-tags, names, or replies to you — "
    "answer that prompt."
)

uid = pwd.getpwnam("kiki2").pw_uid
gid = grp.getgrnam("kiki2").gr_gid
updated = []

for path in sorted(Path("/tmp/group-prompts").glob("*.txt")):
    slug = path.stem
    prompt = path.read_text(encoding="utf-8")
    if prompt.endswith("\n") and prompt.count("\n") == 1 and len(prompt) < 5:
        continue
    # strip single trailing newline for compare, keep content
    original = prompt
    if old.search(prompt):
        prompt2 = old.sub(new, prompt)
    elif "@-tags" in prompt or "names, or replies" in prompt:
        continue
    else:
        # prepend brief rule if completely missing
        prompt2 = new + "\n\n" + prompt.lstrip()

    if prompt2 == original:
        continue

    sql = Path(f"/tmp/prompt-{slug}.sql")
    sql.write_text(
        "UPDATE legacy_groups SET prompt_text = $prompt$"
        + prompt2.rstrip("\n")
        + f"$prompt$ WHERE slug = '{slug}';\n",
        encoding="utf-8",
    )
    subprocess.check_call(["psql", db, "-v", "ON_ERROR_STOP=1", "-f", str(sql)])
    sql.unlink(missing_ok=True)

    ws = Path(f"/srv/kiki2/workspaces/g_{slug}/docs/GROUP_PROMPT.md")
    if ws.parent.is_dir():
        ws.write_text(prompt2 if prompt2.endswith("\n") else prompt2 + "\n", encoding="utf-8")
        os.chown(ws, uid, gid)
        os.chmod(ws, 0o640)
    updated.append(slug)

print("updated:", ", ".join(updated) if updated else "(none)")
PY

psql "$DBURL" -c "SELECT slug, position('Every message' in prompt_text) > 0 AS every_msg, position('@-tags' in prompt_text) > 0 AS mention_cue FROM legacy_groups ORDER BY slug;"
rm -rf /tmp/group-prompts /tmp/tmp-apply-mention-prompts.sh
echo OK
