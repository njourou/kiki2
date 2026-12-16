#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
PROMPT_FILE=/srv/kiki2/workspaces/g_bonganasi/docs/GROUP_PROMPT.md
SQL=/tmp/bonga-prompt-update.sql
{
  printf "UPDATE legacy_groups SET prompt_text = \$prompt\$"
  cat "$PROMPT_FILE"
  printf "\$prompt\$ WHERE slug = 'bonganasi';\n"
} > "$SQL"
psql "$DBURL" -v ON_ERROR_STOP=1 -f "$SQL"
psql "$DBURL" -c "SELECT length(prompt_text) AS prompt_len, position('BONGA_NASI_Registration_Certificate.pdf' in prompt_text) > 0 AS has_cert FROM legacy_groups WHERE slug='bonganasi';"
echo "=== certs only under g_bonganasi ==="
find /srv/kiki2/workspaces -iname '*Registration*' -o -iname '*REGISTRATION_CERT*'
rm -f "$SQL" "/tmp/BONGA NASI Registration Certificate.pdf" "/tmp/REGISTRATION CERT.pdf" /tmp/GROUP_PROMPT.md /tmp/tmp-install-bonga-certs.sh /tmp/tmp-bonga-docs.sh /tmp/tmp-fix-bonga-prompt.sh
echo OK
