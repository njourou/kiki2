from pathlib import Path
import re
from datetime import datetime

cfg = Path("/srv/kiki2/.hermes/config.yaml")
baks = sorted(Path("/srv/kiki2/.hermes").glob("config.yaml.bak-pre-vision-*"))
if not baks:
    raise SystemExit("no pre-vision bak")
src = baks[-1]
print("restoring from", src)
text = src.read_text()
# safety copy of current broken
broken = cfg.with_suffix(cfg.suffix + f".broken-{datetime.now().strftime('%Y%m%d-%H%M%S')}")
broken.write_text(cfg.read_text())
print("saved broken to", broken)

# Patch api_server toolset
def repl(m):
    indent, body = m.group(1), m.group(2)
    items = [x.strip() for x in body.split(",") if x.strip()]
    if "vision" not in items:
        items.append("vision")
    return f"{indent}api_server: [" + ", ".join(items) + "]"


text2, n = re.subn(r"(?m)^(\s*)api_server:\s*\[([^\]]*)\]", repl, text, count=1)
if n != 1:
    raise SystemExit(f"api_server patch failed n={n}")
text = text2

aux = (
    "\nauxiliary:\n"
    "  vision:\n"
    '    provider: "main"\n'
    '    model: "deepseek-flash"\n'
    "    timeout: 60\n"
    "    download_timeout: 30\n"
    '    reasoning_effort: "none"\n'
)

# Insert auxiliary only if missing, just before the active platform_toolsets block
if re.search(r"(?m)^auxiliary:\s*$", text):
    print("auxiliary already exists in bak — leaving")
else:
    marker = "\nplatform_toolsets:\n  api_server:"
    pos = text.find(marker)
    if pos < 0:
        raise SystemExit("platform_toolsets marker missing")
    text = text[:pos] + aux + text[pos:]

cfg.write_text(text)
# validate with ruamel if available
try:
    from ruamel.yaml import YAML

    y = YAML(typ="safe")
    y.allow_duplicate_keys = False
    data = y.load(cfg.read_text())
    print("yaml ok; api_server=", data.get("platform_toolsets", {}).get("api_server"))
    print("auxiliary.vision=", (data.get("auxiliary") or {}).get("vision"))
except Exception as e:
    print("yaml load note:", type(e).__name__, e)
    # still print key lines
    for i, line in enumerate(cfg.read_text().splitlines(), 1):
        if line.startswith("auxiliary:") or line.startswith("platform_toolsets:") or (
            line.strip().startswith("api_server:") and not line.strip().startswith("#")
        ):
            print(f"{i}:{line}")
