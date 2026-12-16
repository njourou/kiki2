#!/usr/bin/env python3
"""Mint Phyll Facebook (and IG) Composio reconnect links; optionally WA-ping Phyll."""
from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

COMPOSIO_API = "https://backend.composio.dev"
CANDIDATE_KEYS = [
    "/srv/kiki2/secrets/composio_user_data.json",
    "/home/ubuntu/.composio/user_data.json",
]
ENTITIES = {
    "instagram": {"user_id": "phyll-instagram", "toolkit": "instagram", "auth_config": "ac_EMmp4oTbaBke"},
    "facebook": {"user_id": "phyll-facebook", "toolkit": "facebook", "auth_config": "ac_TKn5FwVbKY8p"},
}


def load_cfg(path: str) -> dict:
    d = json.loads(Path(path).read_text(encoding="utf-8"))
    return {
        "path": path,
        "api_key": str(d.get("api_key") or "").strip(),
        "org_id": str(d.get("org_id") or "").strip(),
    }


def http(method: str, url: str, headers: dict, body=None, timeout=45):
    raw = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data=raw, method=method)
    for k, v in headers.items():
        req.add_header(k, v)
    if raw is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")


def headers_for(cfg: dict) -> dict:
    return {
        "x-user-api-key": cfg["api_key"],
        "x-org-id": cfg["org_id"],
        "Content-Type": "application/json",
    }


def probe(cfg: dict) -> bool:
    code, body = http(
        "GET",
        COMPOSIO_API + "/api/v3/connected_accounts?" + urllib.parse.urlencode({"limit": "1"}),
        headers_for(cfg),
    )
    print(f"probe {cfg['path']} -> HTTP {code} {body[:180]}")
    return code == 200


def status(cfg: dict, kind: str) -> dict:
    ent = ENTITIES[kind]
    q = urllib.parse.urlencode({
        "user_ids": ent["user_id"],
        "toolkit_slugs": ent["toolkit"],
        "limit": "20",
    })
    code, body = http("GET", COMPOSIO_API + f"/api/v3/connected_accounts?{q}", headers_for(cfg))
    print(f"status {kind}: HTTP {code}")
    try:
        data = json.loads(body)
    except json.JSONDecodeError:
        print(body[:500])
        return {}
    items = data.get("items") or []
    for it in items:
        print(
            f"  - id={it.get('id')} status={it.get('status')} user={it.get('user_id')} "
            f"tk={(it.get('toolkit') or {}).get('slug')}"
        )
    return data


def mint_link(cfg: dict, kind: str) -> str:
    ent = ENTITIES[kind]
    payloads = [
        # v3 connected accounts link
        ("/api/v3/connected_accounts/link", {
            "auth_config_id": ent["auth_config"],
            "user_id": ent["user_id"],
        }),
        ("/api/v3/connected_accounts", {
            "auth_config": {"id": ent["auth_config"]},
            "connection": {"user_id": ent["user_id"]},
        }),
        ("/api/v1/connected_accounts/link", {
            "authConfigId": ent["auth_config"],
            "entityId": ent["user_id"],
            "toolkit_slug": ent["toolkit"],
            "user_id": ent["user_id"],
        }),
        ("/api/v1/connectedAccounts", {
            "authConfigId": ent["auth_config"],
            "entityId": ent["user_id"],
            "redirectUrl": "https://www.phyllcollections.co.ke/",
        }),
    ]
    for path, payload in payloads:
        code, body = http("POST", COMPOSIO_API + path, headers_for(cfg), body=payload)
        print(f"mint {kind} {path} -> HTTP {code} {body[:400]}")
        try:
            data = json.loads(body)
        except json.JSONDecodeError:
            continue
        for key in (
            "redirect_url", "redirectUrl", "redirect_uri",
            "connection_url", "connectionUrl", "url", "link",
        ):
            if isinstance(data.get(key), str) and data[key].startswith("http"):
                return data[key]
        # nested shapes
        for nest in ("data", "response", "connection", "connectedAccount"):
            n = data.get(nest)
            if isinstance(n, dict):
                for key in ("redirect_url", "redirectUrl", "url", "link"):
                    if isinstance(n.get(key), str) and n[key].startswith("http"):
                        return n[key]
    return ""


def main() -> int:
    kinds = sys.argv[1:] or ["facebook"]
    cfg = None
    for path in CANDIDATE_KEYS:
        if not Path(path).exists():
            print(f"missing {path}")
            continue
        c = load_cfg(path)
        if not c["api_key"] or not c["org_id"]:
            print(f"incomplete {path}")
            continue
        if probe(c):
            cfg = c
            break
    if not cfg:
        print("NO_VALID_COMPOSIO_KEY")
        return 2

    print(f"using {cfg['path']} org={cfg['org_id']}")
    links = {}
    for kind in kinds:
        if kind not in ENTITIES:
            print(f"unknown kind {kind}")
            continue
        status(cfg, kind)
        url = mint_link(cfg, kind)
        links[kind] = url
        print(f"LINK_{kind.upper()}={url or 'FAILED'}")

    out = Path("/tmp/phyll_reconnect_links.json")
    out.write_text(json.dumps({"cfg_path": cfg["path"], "links": links}, indent=2), encoding="utf-8")
    print(f"wrote {out}")
    return 0 if all(links.values()) else 1


if __name__ == "__main__":
    raise SystemExit(main())
