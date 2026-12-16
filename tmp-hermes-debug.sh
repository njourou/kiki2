#!/bin/bash
set -euo pipefail
systemctl is-active kiki2-hermes
ss -lntp | grep -E '19642|hermes' || netstat -lntp 2>/dev/null | grep 19642 || true
journalctl -u kiki2-hermes --since '10 minutes ago' --no-pager | tail -80
echo '==== agent/errors ===='
tail -40 /srv/kiki2/.hermes/logs/agent.log
echo '==== errors ===='
tail -40 /srv/kiki2/.hermes/logs/errors.log
echo '==== gateway ===='
tail -40 /srv/kiki2/.hermes/logs/gateway.log
echo '==== tools section end of config ===='
tail -20 /srv/kiki2/.hermes/config.yaml
