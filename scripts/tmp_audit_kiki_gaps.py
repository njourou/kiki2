from pathlib import Path
import re

cfg = Path("/srv/kiki2/.hermes/config.yaml").read_text()
print("=== config hits ===")
for i, l in enumerate(cfg.splitlines(), 1):
    if any(
        k in l
        for k in (
            "platform_toolsets",
            "api_server",
            "vision",
            "disabled_toolsets",
            "auxiliary",
            "openrouter",
            "OpenRouter",
        )
    ):
        print(f"{i}:{l}")

print("=== hermes env (redacted) ===")
for l in Path("/srv/kiki2/.hermes/.env").read_text().splitlines():
    up = l.upper()
    if any(k in up for k in ["OPENROUTER", "VISION", "AUX", "API_KEY", "GEMINI", "OPENAI", "ANTHROPIC"]):
        if "=" in l and not l.strip().startswith("#"):
            k, v = l.split("=", 1)
            print(f"{k}=SET len={len(v.strip())}")
        else:
            print(l)

print("=== secrets key names ===")
for p in Path("/srv/kiki2/secrets").glob("*"):
    if p.is_file():
        txt = p.read_text(errors="ignore")
        for l in txt.splitlines():
            if re.search(r"OPENROUTER|VISION|GEMINI", l, re.I) and "=" in l:
                k = l.split("=", 1)[0]
                flagged = "COMMENT" if l.strip().startswith("#") else "SET"
                print(p.name, flagged, k)

import psycopg2

env = Path("/srv/kiki2/secrets/kiki2.env").read_text()
db = [l.split("=", 1)[1].strip().strip('"').strip("'") for l in env.splitlines() if l.startswith("DATABASE_URL=")][0]
conn = psycopg2.connect(db)
cur = conn.cursor()
cur.execute(
    "select column_name, data_type from information_schema.columns where table_name='reminders' order by ordinal_position"
)
print("=== reminders cols ===")
for r in cur.fetchall():
    print(r)
cur.execute("select count(*), coalesce(sum(case when status='pending' then 1 else 0 end),0) from reminders")
print("counts total/pending", cur.fetchone())
cur.execute(
    """
    select r.id, u.phone_e164, r.fire_at, r.recurrence, r.status, left(r.body,80)
    from reminders r
    join users u on u.id = r.user_id
    where u.phone_e164 like '%725548525%' or u.phone_e164 like '%710100793%'
    order by r.id desc limit 20
    """
)
print("=== phyll/shem reminders ===")
for r in cur.fetchall():
    print(r)
cur.execute("select id, phone_e164, display_name, workspace_id from users where phone_e164 like '%725548525%'")
print("phyll user", cur.fetchall())
conn.close()
