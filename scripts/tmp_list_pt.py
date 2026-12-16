from pathlib import Path

t = Path("/srv/kiki2/.hermes/config.yaml").read_text().splitlines()
for i, line in enumerate(t, 1):
    s = line.strip()
    if "platform_toolsets" in line or (s.startswith("api_server:") and not s.startswith("#")):
        print(f"{i}:{line}")

# Also check if there's an empty platform_toolsets: key earlier
for i, line in enumerate(t, 1):
    if line == "platform_toolsets:" or line.startswith("platform_toolsets:"):
        print("KEY", i, repr(line))
        for j in range(i, min(i + 12, len(t) + 1)):
            print(f"  {j}:{t[j-1]}")
