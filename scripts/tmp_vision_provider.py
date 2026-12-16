from pathlib import Path
import re
import subprocess

cfg_path = Path("/srv/kiki2/.hermes/config.yaml")
cfg = cfg_path.read_text()
print("=== top-level model/provider (uncommented) ===")
for i, l in enumerate(cfg.splitlines(), 1):
    if re.match(r"^(model|provider|base_url)\s*:", l):
        print(f"{i}:{l}")
    if re.match(r"^  (model|provider|base_url)\s*:", l) and i < 200:
        print(f"{i}:{l}")

# show first 120 non-comment non-empty lines
print("=== first meaningful config lines ===")
n = 0
for i, l in enumerate(cfg.splitlines(), 1):
    s = l.strip()
    if not s or s.startswith("#"):
        continue
    print(f"{i}:{l}")
    n += 1
    if n >= 80:
        break

print("=== hermes service ===")
print(Path("/etc/systemd/system/kiki2-hermes.service").read_text()[:2000])

print("=== secrets key names only ===")
for p in sorted(Path("/srv/kiki2/secrets").glob("*")):
    if not p.is_file():
        continue
    for l in p.read_text(errors="ignore").splitlines():
        if "=" in l and not l.strip().startswith("#"):
            k = l.split("=", 1)[0].strip()
            if re.search(r"KEY|TOKEN|MODEL|PROVIDER|VISION|OPENROUTER|GEMINI|DEEPSEEK", k, re.I):
                print(p.name, k)

# DB via psql
print("=== reminders via psql ===")
env = Path("/srv/kiki2/secrets/kiki2.env").read_text()
db = [l.split("=", 1)[1].strip().strip('"').strip("'") for l in env.splitlines() if l.startswith("DATABASE_URL=")][0]
sql = """
SELECT r.id::text, u.phone_e164, r.fire_at, r.recurrence, r.status, left(r.body,80), r.fired_at
FROM reminders r JOIN users u ON u.id=r.user_id
WHERE u.phone_e164 LIKE '%725548525%' OR u.phone_e164 LIKE '%710100793%'
ORDER BY r.id DESC LIMIT 20;
"""
out = subprocess.check_output(["psql", db, "-c", sql], text=True)
print(out)
out2 = subprocess.check_output(
    [
        "psql",
        db,
        "-c",
        "SELECT id::text, phone_e164, display_name, workspace_id FROM users WHERE phone_e164 LIKE '%725548525%';",
    ],
    text=True,
)
print(out2)

# native vision capability probe from hermes code comments / main model
envh = Path("/srv/kiki2/.hermes/.env").read_text()
for l in envh.splitlines():
    if l.startswith("LLM_") or l.startswith("MODEL") or (l.startswith("DEEPSEEK") and "=" in l):
        if "=" in l and not l.strip().startswith("#"):
            k, v = l.split("=", 1)
            print("hermes.env", k, "len", len(v.strip()))
        else:
            print("hermes.env", l)
