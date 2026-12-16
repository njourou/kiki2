#!/bin/bash
set -euo pipefail
KEY='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIApyhygDWdC76Pzu0BvVQM/ZHIvm+l4suNYw1mnYHB4F phoebe-box'
FP='AAAAC3NzaC1lZDI1NTE5AAAAIApyhygDWdC76Pzu0BvVQM/ZHIvm+l4suNYw1mnYHB4F'

for home in /root /home/ubuntu; do
  if [ ! -d "$home" ]; then
    continue
  fi
  mkdir -p "$home/.ssh"
  auth="$home/.ssh/authorized_keys"
  touch "$auth"
  if grep -qF "$FP" "$auth" 2>/dev/null; then
    echo "already: $auth"
  else
    echo "$KEY" >> "$auth"
    echo "added: $auth"
  fi
  chmod 700 "$home/.ssh"
  chmod 600 "$auth"
  owner=$(stat -c '%U:%G' "$home")
  chown -R "$owner" "$home/.ssh"
done

grep -n 'phoebe-box' /root/.ssh/authorized_keys /home/ubuntu/.ssh/authorized_keys 2>/dev/null || true
