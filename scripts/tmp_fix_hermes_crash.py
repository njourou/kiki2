from pathlib import Path
import subprocess
from datetime import datetime

print(subprocess.check_output(["journalctl", "-u", "kiki2-hermes", "-n", "80", "--no-pager"], text=True))

# list config backups
home = Path("/srv/kiki2/.hermes")
baks = sorted(home.glob("config.yaml*"), key=lambda p: p.stat().st_mtime, reverse=True)
for p in baks[:20]:
    print(p, p.stat().st_mtime, p.stat().st_size)

# Try known-good: the corrupt backup Hermes saved might be wrong; look for last good
# Also check backups/config
for p in sorted((home / "backups" / "config").glob("*"), key=lambda x: x.stat().st_mtime, reverse=True)[:15]:
    print("cfgbak", p.name, p.stat().st_size)
