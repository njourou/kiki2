#!/bin/bash
set -euo pipefail
mkdir -p /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors
install -m 0640 -o kiki2 -g kiki2 /tmp/Kingdom_Sacco_TOR_Backend_Redesign.pdf /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/
install -m 0640 -o kiki2 -g kiki2 /tmp/TOR_Payment_Integration.pdf /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/
install -m 0640 -o kiki2 -g kiki2 /tmp/USSD_TOR.pdf /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/

if ! command -v pdftotext >/dev/null 2>&1; then
  apt-get update -qq && apt-get install -y -qq poppler-utils >/dev/null
fi

OUT=/tmp/kingdom-tor-extract.txt
: > "$OUT"
for f in \
  /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/Kingdom_Sacco_TOR_Backend_Redesign.pdf \
  /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/TOR_Payment_Integration.pdf \
  /srv/kiki2/workspaces/g_bonganasi/docs/kingdom_tors/USSD_TOR.pdf
do
  echo "===== $(basename "$f") =====" >> "$OUT"
  pdftotext -layout "$f" - >> "$OUT" || true
  echo >> "$OUT"
done
wc -l "$OUT"
echo DONE
