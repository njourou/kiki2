import json
import os
import urllib.request
from pathlib import Path

env = Path("/srv/kiki2/secrets/kiki2.env").read_text()
key = [
    l.split("=", 1)[1].strip().strip('"').strip("'")
    for l in env.splitlines()
    if l.startswith("DEEPSEEK_API_KEY=")
][0]
print("key_len", len(key))

# list models
req = urllib.request.Request(
    "https://api.deepseek.com/models",
    headers={"Authorization": f"Bearer {key}"},
)
try:
    with urllib.request.urlopen(req, timeout=30) as r:
        data = json.load(r)
    ids = [m.get("id") for m in data.get("data", [])]
    print("models", ids)
    print("visionish", [i for i in ids if i and ("vl" in i.lower() or "vision" in i.lower() or "image" in i.lower())])
except Exception as e:
    print("models_err", type(e).__name__, e)

# try a tiny multimodal call with deepseek-chat (expect fail if no vision)
import base64
from io import BytesIO

try:
    from PIL import Image
except ImportError:
    import subprocess

    subprocess.check_call(["pip", "install", "--user", "pillow", "-q"])
    from PIL import Image

img = Image.new("RGB", (64, 64), (200, 40, 40))
buf = BytesIO()
img.save(buf, format="PNG")
b64 = base64.b64encode(buf.getvalue()).decode()
payload = {
    "model": "deepseek-chat",
    "messages": [
        {
            "role": "user",
            "content": [
                {"type": "text", "text": "What dominant color is this image? One word."},
                {"type": "image_url", "image_url": {"url": f"data:image/png;base64,{b64}"}},
            ],
        }
    ],
    "max_tokens": 32,
}
req2 = urllib.request.Request(
    "https://api.deepseek.com/chat/completions",
    data=json.dumps(payload).encode(),
    headers={"Authorization": f"Bearer {key}", "Content-Type": "application/json"},
    method="POST",
)
try:
    with urllib.request.urlopen(req2, timeout=60) as r:
        out = json.load(r)
    print("chat_vision_ok", out["choices"][0]["message"]["content"])
except Exception as e:
    body = getattr(e, "read", lambda: b"")()
    print("chat_vision_err", type(e).__name__, e, body[:300])

# hermes resolve_vision probe
import sys

sys.path.insert(0, "/srv/kiki2/.hermes/hermes-agent")
os.environ["HOME"] = "/srv/kiki2"
os.environ["HERMES_HOME"] = "/srv/kiki2/.hermes"
os.environ["DEEPSEEK_API_KEY"] = key
try:
    from tools.vision_tools import check_vision_requirements, _should_use_native_vision_fast_path

    print("native_fast", _should_use_native_vision_fast_path())
    print("check_vision", check_vision_requirements())
except Exception as e:
    print("hermes_probe_err", type(e).__name__, e)
