#!/bin/bash
set -euo pipefail

DOC=/srv/kiki2/workspaces/g_bonganasi/docs
install -m 0640 -o kiki2 -g kiki2 \
  "/tmp/BONGA NASI Registration Certificate.pdf" \
  "$DOC/BONGA_NASI_Registration_Certificate.pdf"
install -m 0640 -o kiki2 -g kiki2 \
  "/tmp/REGISTRATION CERT.pdf" \
  "$DOC/REGISTRATION_CERT.pdf"
install -m 0640 -o kiki2 -g kiki2 \
  /tmp/GROUP_PROMPT.md \
  "$DOC/GROUP_PROMPT.md"

# Keep DB group context in sync (Hermes injects legacy_groups.prompt_text).
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -v ON_ERROR_STOP=1 <<SQL
UPDATE legacy_groups
SET prompt_text = \$prompt\$$(cat /tmp/GROUP_PROMPT.md)\$prompt\$,
    updated_at = NOW()
WHERE slug = 'bonganasi';
SQL

echo === docs ===
ls -la "$DOC"
echo === verify only this group has certs ===
find /srv/kiki2/workspaces -iname '*Registration*' -o -iname '*REGISTRATION*' 2>/dev/null
rm -f "/tmp/BONGA NASI Registration Certificate.pdf" "/tmp/REGISTRATION CERT.pdf" /tmp/GROUP_PROMPT.md /tmp/tmp-install-bonga-certs.sh
echo OK
