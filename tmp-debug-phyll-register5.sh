#!/bin/bash
set -euo pipefail
sed -n '420,580p' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py
echo '==== _load_plugin_scoped body ===='
sed -n '559,700p' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py
