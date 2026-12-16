#!/usr/bin/env python3
"""Read-only dump of Kiki1 WhatsApp groups (prompts + prefs) → JSON."""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

CHATS = Path("/home/ubuntu/.hermes/profiles/amani/chats.yaml")
PROMPTS = Path("/home/ubuntu/.hermes/profiles/amani/prompts")
PREFS = Path("/home/ubuntu/customers/prefs")


def parse_groups(text: str) -> list[dict]:
    # Split on top-level keys under chats (2-space indent)
    items = []
    blocks = re.split(r"\n(?=  [A-Za-z0-9_-]+:\s*\n)", text)
    for block in blocks:
        if "group: true" not in block and "group_memory: true" not in block:
            continue
        mslug = re.match(r"\s*([A-Za-z0-9_-]+):\s*\n", block)
        if not mslug:
            continue
        slug = mslug.group(1)
        ids = re.findall(r"-\s*([0-9]+(?:-\d+)?@g\.us)", block)
        if not ids:
            continue
        mp = re.search(r"prompt:\s*([A-Za-z0-9_.-]+)", block)
        prompt_file = mp.group(1) if mp else f"group_{slug}.md"
        if not prompt_file.endswith(".md"):
            prompt_file += ".md"
        items.append({"slug": slug, "jid": ids[0], "prompt_file": prompt_file})
    return items


def prefs_memory(slug: str) -> str:
    p = PREFS / f"{slug}.json"
    if not p.exists():
        return ""
    try:
        data = json.loads(p.read_text(encoding="utf-8"))
    except Exception:
        return p.read_text(encoding="utf-8", errors="replace")[:4000]
    lines = []
    if data.get("preferred_name"):
        lines.append(f"Preferred name: {data['preferred_name']}")
    if data.get("group_name"):
        lines.append(f"Group name: {data['group_name']}")
    if data.get("topic"):
        lines.append(f"Topic: {data['topic']}")
    if data.get("chat_style"):
        lines.append(f"Chat style: {data['chat_style']}")
    if data.get("notes"):
        lines.append(f"Notes: {data['notes']}")
    mem = data.get("memory") or {}
    facts = mem.get("facts") if isinstance(mem, dict) else None
    if isinstance(facts, list):
        for f in facts:
            if f:
                lines.append(f"- {f}")
    if data.get("facts") and isinstance(data["facts"], list):
        for f in data["facts"]:
            if f:
                lines.append(f"- {f}")
    for task in data.get("standing_tasks") or []:
        if isinstance(task, dict):
            lines.append(f"Standing task: {json.dumps(task, ensure_ascii=False)}")
    if data.get("intro_copy"):
        lines.append(f"Intro: {data['intro_copy']}")
    return "\n".join(lines).strip()


def main() -> int:
    if not CHATS.exists():
        print("[]")
        print("no chats.yaml", file=sys.stderr)
        return 0
    text = CHATS.read_text(encoding="utf-8", errors="replace")
    out = []
    for g in parse_groups(text):
        prompt_path = PROMPTS / g["prompt_file"]
        prompt = ""
        if prompt_path.exists():
            prompt = prompt_path.read_text(encoding="utf-8", errors="replace").strip()
        # Rewrite v1 home paths for kiki2
        prompt = prompt.replace("home/" + g["slug"] + "/", "/workspace/")
        prompt = re.sub(r"home/[A-Za-z0-9_-]+/", "/workspace/", prompt)
        mem = prefs_memory(g["slug"])
        display = g["slug"]
        if mem:
            for line in mem.splitlines():
                if line.lower().startswith("group name:"):
                    display = line.split(":", 1)[1].strip() or display
                if line.lower().startswith("preferred name:"):
                    display = line.split(":", 1)[1].strip() or display
        out.append({
            "jid": g["jid"],
            "slug": g["slug"],
            "display_name": display,
            "prompt": prompt,
            "memory": mem,
            "source": "v1",
        })
    json.dump(out, sys.stdout, ensure_ascii=False, indent=2)
    sys.stdout.write("\n")
    print(f"dumped {len(out)} groups", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
