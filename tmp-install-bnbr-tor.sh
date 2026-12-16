#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/g_bonganasi/docs/bnbr_website_tor
mkdir -p "$DEST"
install -m 0640 -o kiki2 -g kiki2 /tmp/bnbr-tor/*.jpg "$DEST/"
# brief index for Kiki
cat > /tmp/bnbr-tor-readme.md <<'MD'
# BNBR Website Re-design TOR (source images)

Source: https://x.com/gracewambugu_/status/2125603732922794101
Apply: procurement@basicneedskenya.org
Deadline: 2 December 2026

Pages: BNBR_Website_TOR_p01.jpg … p09.jpg (photo/4 = p04).
Existing Bonga Nasi responses in /workspace/docs/:
- BNBR_Technical_Proposal_BongaNasi.pdf
- BNBR_Financial_Proposal_BongaNasi.pdf
MD
install -m 0640 -o kiki2 -g kiki2 /tmp/bnbr-tor-readme.md "$DEST/README.md"
chown -R kiki2:kiki2 "$DEST"
ls -la "$DEST"
rm -rf /tmp/bnbr-tor /tmp/bnbr-tor-readme.md /tmp/tmp-install-bnbr-tor.sh
echo OK
