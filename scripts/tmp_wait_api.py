import subprocess
import time

subprocess.check_call(["systemctl", "restart", "kiki2-hermes"])
up = False
for i in range(15):
    time.sleep(2)
    out = subprocess.check_output(["ss", "-lntp"], text=True)
    if ":19642" in out:
        print("UP")
        for line in out.splitlines():
            if "19642" in line:
                print(line)
        up = True
        break
    print("wait", i + 1)
if not up:
    print("NOT UP")
log = subprocess.check_output(
    ["journalctl", "-u", "kiki2-hermes", "--since", "2 min ago", "--no-pager"],
    text=True,
)
for line in log.splitlines():
    low = line.lower()
    if any(k in low for k in ("api_server", "19642", "error", "fail", "vision", "toolset", "duplicate", "formatting")):
        print(line)
