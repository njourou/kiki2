import base64
import json
import urllib.request
from io import BytesIO
from pathlib import Path

env = Path("/srv/kiki2/secrets/kiki2.env").read_text()
key = [
    l.split("=", 1)[1].strip().strip('"').strip("'")
    for l in env.splitlines()
    if l.startswith("API_SERVER_KEY=")
][0]

# Pick a recent inbox image from Phyll workspace if any
root = Path("/srv/kiki2/workspaces/u_254725548525/inbox")
img = None
if root.exists():
    cands = sorted(root.rglob("*"), key=lambda p: p.stat().st_mtime, reverse=True)
    for p in cands:
        if p.suffix.lower() in {".jpg", ".jpeg", ".png", ".webp"} and p.is_file():
            img = p
            break
print("image", img)

# Call Hermes tools endpoint if available, else /v1/chat with tool
# Prefer direct vision via sessions chat instructing tool — simpler: call OpenAI-compatible
# Check tool presence by listing tools on a session create/chat.

# Create tiny PNG in /tmp and ask via api if there's a vision test route.
# Use hermes API: POST /v1/chat/completions with tools disabled isn't enough.
# Directly invoke through python hermes tool handler in venv if possible.

# Smoke 1: deepseek multimodal still works
from PIL import Image

im = Image.new("RGB", (96, 64), (30, 140, 220))
buf = BytesIO()
im.save(buf, format="PNG")
b64 = base64.b64encode(buf.getvalue()).decode()
payload = {
    "model": "deepseek-flash",
    "messages": [
        {
            "role": "user",
            "content": [
                {"type": "text", "text": "What is the dominant color? One word."},
                {"type": "image_url", "image_url": {"url": f"data:image/png;base64,{b64}"}},
            ],
        }
    ],
    "max_tokens": 16,
}
dkey = [
    l.split("=", 1)[1].strip().strip('"').strip("'")
    for l in env.splitlines()
    if l.startswith("DEEPSEEK_API_KEY=")
][0]
req = urllib.request.Request(
    "https://api.deepseek.com/chat/completions",
    data=json.dumps(payload).encode(),
    headers={"Authorization": f"Bearer {dkey}", "Content-Type": "application/json"},
    method="POST",
)
with urllib.request.urlopen(req, timeout=60) as r:
    out = json.load(r)
print("deepseek_vision", out["choices"][0]["message"]["content"])

# Smoke 2: hermes api_server has vision tool registered
req2 = urllib.request.Request(
    "http://127.0.0.1:19642/api/tools",
    headers={"Authorization": f"Bearer {key}"},
)
try:
    with urllib.request.urlopen(req2, timeout=20) as r:
        tools = json.load(r)
    names = []
    if isinstance(tools, dict):
        data = tools.get("data") or tools.get("tools") or tools
        if isinstance(data, list):
            for t in data:
                if isinstance(t, dict):
                    names.append((t.get("function") or t).get("name") if isinstance(t.get("function"), dict) else t.get("name"))
    print("tools_endpoint", type(tools).__name__, "vision_analyze" in json.dumps(tools), "sample", names[:20])
except Exception as e:
    print("tools_endpoint_err", type(e).__name__, e)

# Smoke 3: Phyll reminders pending
import subprocess

db = [
    l.split("=", 1)[1].strip().strip('"').strip("'")
    for l in env.splitlines()
    if l.startswith("DATABASE_URL=")
][0]
print(
    subprocess.check_output(
        [
            "psql",
            db,
            "-c",
            "SELECT fire_at AT TIME ZONE 'Africa/Nairobi' AS eat, recurrence, status, left(body,60) FROM reminders WHERE phone_e164='+254725548525' AND status='pending' ORDER BY fire_at;",
        ],
        text=True,
    )
)
