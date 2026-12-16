from pathlib import Path

p = Path("/srv/kiki2/.hermes/config.yaml")
t = p.read_text()
idx = t.find('provider: "main"')
print("context:\n", t[max(0, idx - 250) : idx + 300])
print("--- platform_toolsets count", t.count("platform_toolsets:"))

# Remove the broken insertion (vision block that isn't under auxiliary)
broken = '''  vision:
    provider: "main"
    model: "deepseek-flash"
    timeout: 60
    download_timeout: 30
    reasoning_effort: "none"

'''
if broken not in t:
    raise SystemExit("broken block not found")
t = t.replace(broken, "", 1)

# Ensure a proper auxiliary.vision block exists once, before the real platform_toolsets
aux = '''auxiliary:
  vision:
    provider: "main"
    model: "deepseek-flash"
    timeout: 60
    download_timeout: 30
    reasoning_effort: "none"

'''
# Find the active (uncommented) platform_toolsets line
marker = "\nplatform_toolsets:\n  api_server:"
pos = t.find(marker)
if pos < 0:
    raise SystemExit("active platform_toolsets not found")
# Avoid double-insert
if 'auxiliary:\n  vision:\n    provider: "main"' not in t:
    t = t[:pos] + "\n" + aux + t[pos + 1 :]  # keep leading newline via marker

# Deduplicate accidental duplicate platform_toolsets keys by leaving YAML as-is if comments remain
p.write_text(t)
text = p.read_text()
# verify
print("api_server line:")
for line in text.splitlines():
    if "api_server:" in line and not line.strip().startswith("#"):
        print(line)
print("auxiliary vision active lines:")
grab = False
for line in text.splitlines():
    if line.startswith("auxiliary:"):
        grab = True
    if grab:
        print(line)
        if line.startswith("platform_toolsets:"):
            break
        if grab and line and not line.startswith(" ") and not line.startswith("auxiliary:"):
            if not line.startswith("platform_toolsets") and line.endswith(":"):
                # another top-level after aux
                if not line.startswith("vision"):
                    break
