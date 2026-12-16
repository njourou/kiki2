from pathlib import Path
import subprocess

t = Path("/srv/kiki2/.hermes/config.yaml").read_text().splitlines()
print("=== around 1460-1485 ===")
for i in range(1455, 1490):
    print(f"{i}:{t[i-1]}")
print("=== around auxiliary ===")
for i, line in enumerate(t, 1):
    if line.startswith("auxiliary:"):
        for j in range(i, min(i + 20, len(t) + 1)):
            print(f"{j}:{t[j-1]}")
        break

print("=== ss hermes ===")
print(subprocess.check_output(["ss", "-lntp"], text=True))
print("=== systemctl ===")
print(subprocess.check_output(["systemctl", "is-active", "kiki2-hermes"], text=True))
print(subprocess.check_output(["journalctl", "-u", "kiki2-hermes", "-n", "25", "--no-pager"], text=True))
