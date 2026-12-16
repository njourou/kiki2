import os
import signal
import subprocess
import time
from pathlib import Path

# Stop systemd unit first so it stops thrashing
subprocess.call(["systemctl", "stop", "kiki2-hermes"])
time.sleep(2)

# Kill orphan gateway processes for kiki2 hermes home
out = subprocess.check_output(["ps", "aux"], text=True)
killed = []
for line in out.splitlines():
    if "hermes" not in line.lower():
        continue
    if "/srv/kiki2/.hermes" not in line and "HERMES_HOME=/srv/kiki2" not in line:
        # still catch gateway run under kiki2 user
        if "kiki2" not in line and "/srv/kiki2/" not in line:
            continue
    parts = line.split()
    try:
        pid = int(parts[1])
    except Exception:
        continue
    if pid == os.getpid():
        continue
    try:
        os.kill(pid, signal.SIGTERM)
        killed.append(pid)
    except ProcessLookupError:
        pass

print("SIGTERM", killed)
time.sleep(3)
# force
out = subprocess.check_output(["ps", "aux"], text=True)
for line in out.splitlines():
    if "/srv/kiki2/.hermes" in line and "hermes" in line.lower():
        parts = line.split()
        try:
            pid = int(parts[1])
            os.kill(pid, signal.SIGKILL)
            print("SIGKILL", pid)
        except Exception:
            pass

# Ensure config is the repaired good one with vision
good = Path("/srv/kiki2/.hermes/backups/config/config.yaml.good.20261208-015836")
cfg = Path("/srv/kiki2/.hermes/config.yaml")
if good.exists():
    # patch vision into good if needed
    text = good.read_text()
else:
    text = Path("/srv/kiki2/.hermes/config.yaml.bak-pre-vision-20261208-014740").read_text()

import re

def repl(m):
    indent, body = m.group(1), m.group(2)
    items = [x.strip() for x in body.split(",") if x.strip()]
    if "vision" not in items:
        items.append("vision")
    return f"{indent}api_server: [" + ", ".join(items) + "]"

text2, n = re.subn(r"(?m)^(\s*)api_server:\s*\[([^\]]*)\]", repl, text, count=1)
print("api_server patches", n)
text = text2
if 'auxiliary:\n  vision:\n    provider: "main"' not in text:
    aux = (
        "\nauxiliary:\n"
        "  vision:\n"
        '    provider: "main"\n'
        '    model: "deepseek-flash"\n'
        "    timeout: 60\n"
        "    download_timeout: 30\n"
        '    reasoning_effort: "none"\n'
    )
    marker = "\nplatform_toolsets:\n  api_server:"
    pos = text.find(marker)
    if pos < 0:
        raise SystemExit("marker missing")
    text = text[:pos] + aux + text[pos:]

cfg.write_text(text)
import yaml

data = yaml.safe_load(cfg.read_text())
print("tools", data.get("platform_toolsets", {}).get("api_server"))
print("aux", data.get("auxiliary"))

subprocess.check_call(["systemctl", "reset-failed", "kiki2-hermes"])
subprocess.check_call(["systemctl", "start", "kiki2-hermes"])
for i in range(20):
    time.sleep(2)
    ss = subprocess.check_output(["ss", "-lntp"], text=True)
    if ":19642" in ss:
        print("API UP")
        for line in ss.splitlines():
            if "19642" in line:
                print(line)
        break
    print("wait", i + 1)
else:
    print("API still down")
    print(subprocess.check_output(["journalctl", "-u", "kiki2-hermes", "-n", "40", "--no-pager"], text=True))

print("active", subprocess.check_output(["systemctl", "is-active", "kiki2-hermes"], text=True).strip())
