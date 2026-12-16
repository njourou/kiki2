import json
import urllib.request
from pathlib import Path

env = Path("/srv/kiki2/secrets/kiki2.env").read_text()
key = [
    l.split("=", 1)[1].strip().strip('"').strip("'")
    for l in env.splitlines()
    if l.startswith("API_SERVER_KEY=")
][0]

# Create a short session and ask for tools via chat that forces vision
# Use /v1/models or sessions API
headers = {"Authorization": f"Bearer {key}", "Content-Type": "application/json"}

# List sessions endpoint health
req = urllib.request.Request("http://127.0.0.1:19642/api/sessions?limit=1", headers={"Authorization": f"Bearer {key}"})
with urllib.request.urlopen(req, timeout=30) as r:
    print("sessions", r.status)

# Directly call vision_analyze through a one-shot chat on api with tool
img = "/srv/kiki2/workspaces/u_254725548525/inbox/image-cfcdcc.jpg"
# Hermes sandbox path mapping: for api_server sessions workspace may differ.
# Use file:// or absolute path vision_analyze accepts.
payload = {
    "model": "kiki2",
    "messages": [
        {
            "role": "user",
            "content": f"Call vision_analyze on this image path and describe the product in one short sentence: {img}",
        }
    ],
    "tools": "auto",
}
# Try OpenAI-compatible /v1/chat/completions
for path in ("/v1/chat/completions", "/api/chat/completions"):
    try:
        req = urllib.request.Request(
            "http://127.0.0.1:19642" + path,
            data=json.dumps(payload).encode(),
            headers=headers,
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=120) as r:
            body = r.read()
        print(path, "status", r.status, "len", len(body))
        d = json.loads(body)
        # print compact
        print(json.dumps(d, indent=2)[:1500])
        break
    except Exception as e:
        print(path, type(e).__name__, e)

# Confirm worker has send tool string
import subprocess

print(
    "worker_has_send",
    "send_whatsapp_file"
    in subprocess.check_output(["strings", "/srv/kiki2/bin/kiki2-worker"], text=True, errors="ignore"),
)
print(
    "worker_active",
    subprocess.check_output(["systemctl", "is-active", "kiki2-worker"], text=True).strip(),
)
