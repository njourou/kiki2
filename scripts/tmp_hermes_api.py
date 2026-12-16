from pathlib import Path
import re
import subprocess
import time

# Find ALL un-commented platform_toolsets
lines = Path("/srv/kiki2/.hermes/config.yaml").read_text().splitlines()
print("uncommented platform_toolsets occurrences:")
for i, line in enumerate(lines, 1):
    if re.match(r"^platform_toolsets\s*:", line):
        print(i, repr(line))

# Validate with pyyaml if present
for mod in ("yaml", "ruamel.yaml"):
    try:
        if mod == "yaml":
            import yaml

            data = yaml.safe_load(Path("/srv/kiki2/.hermes/config.yaml").read_text())
            print("pyyaml ok keys", "platform_toolsets" in data, "auxiliary" in data)
            print("api_server tools", (data or {}).get("platform_toolsets", {}).get("api_server"))
        break
    except Exception as e:
        print(mod, "fail", type(e).__name__, e)

# hermes process env / recent log for api server
print("pids", subprocess.check_output(["pgrep", "-a", "hermes"], text=True))
out = subprocess.check_output(
    ["journalctl", "-u", "kiki2-hermes", "--since", "01:58:37", "--no-pager"],
    text=True,
)
print(out[-4000:])

# Check if API_SERVER vars are in process
pid = subprocess.check_output(["pgrep", "-n", "-f", "hermes gateway"], text=True).strip().splitlines()[-1]
env = Path(f"/proc/{pid}/environ").read_bytes().split(b"\0")
for e in env:
    s = e.decode(errors="ignore")
    if "API_SERVER" in s or "HERMES_HOME" in s:
        print("env", s)
