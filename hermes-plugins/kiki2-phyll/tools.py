"""Phyll Collections tools — Hermes-native, Phyll WhatsApp session only."""

from __future__ import annotations

import json
import logging
import os
import re
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, Callable, Optional

logger = logging.getLogger("kiki2_phyll")

PHYLL_SESSION = "kiki2-u_254725548525"
PHYLL_WORKSPACE = Path("/srv/kiki2/workspaces/u_254725548525")
COMPOSIO_API = "https://backend.composio.dev"
CATALOG_API = "https://phyll.marcktech.africa/api/products"
SHOP_URL = "https://www.phyllcollections.co.ke/"
IG_USER_ID = "28922970967353655"
FB_PAGE_ID = "1979443465690154"

ENTITIES = {
    "instagram": {"user_id": "phyll-instagram", "toolkit": "instagram"},
    "facebook": {"user_id": "phyll-facebook", "toolkit": "facebook"},
}

WRITE_MARKERS = (
    "CREATE", "PUBLISH", "SEND", "REPLY", "DELETE", "UPDATE", "UPLOAD",
    "ADD_", "ASSIGN", "REMOVE", "LIKE", "UNLIKE",
)

TOOLSET = "kiki2-phyll"


def _session_id(kwargs: dict) -> str:
    sid = str(kwargs.get("session_id") or "").strip()
    if sid:
        return sid
    try:
        from gateway.session_context import get_session_env
        sid = (get_session_env("HERMES_SESSION_ID", "") or "").strip()
    except Exception:
        sid = ""
    if sid:
        return sid
    return (os.environ.get("HERMES_SESSION_ID") or "").strip()


def _phyll_session_ok(**kwargs) -> bool:
    return _session_id(kwargs) == PHYLL_SESSION


def _check_fn() -> bool:
    # Do NOT session-gate here: check_fn verdicts are cached process-wide.
    # Session scoping is enforced inside each handler via session_id kwargs.
    try:
        _composio_cfg()
        return True
    except Exception:
        return False


def _deny() -> str:
    return json.dumps({
        "ok": False,
        "error": "phyll tools are only available on Phyll Collections WhatsApp (+254725548525).",
    })


def _live() -> bool:
    v = (os.environ.get("PHYLL_LIVE") or "").strip().lower()
    return v in ("1", "true", "yes", "on")


def _composio_cfg() -> dict[str, str]:
    path = (
        os.environ.get("COMPOSIO_USER_DATA")
        or os.environ.get("KIKI2_COMPOSIO_USER_DATA")
        or "/srv/kiki2/secrets/composio_user_data.json"
    )
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    api_key = str(data.get("api_key") or "").strip()
    org_id = str(data.get("org_id") or "").strip()
    if not api_key or not org_id:
        raise RuntimeError("composio user_data missing api_key/org_id")
    return {"api_key": api_key, "org_id": org_id}


def _http_json(method: str, url: str, headers: dict[str, str], body: Any = None, timeout: int = 90) -> dict[str, Any]:
    raw = None if body is None else json.dumps(body).encode("utf-8")
    req = urllib.request.Request(url, data=raw, method=method)
    for k, v in headers.items():
        req.add_header(k, v)
    if raw is not None and "Content-Type" not in headers:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as res:
            payload = res.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        err_body = e.read().decode("utf-8", errors="replace")[:300]
        raise RuntimeError(f"HTTP {e.code}: {err_body}") from e
    if not payload.strip():
        return {}
    try:
        out = json.loads(payload)
    except json.JSONDecodeError:
        return {"raw": payload[:2000]}
    if not isinstance(out, dict):
        return {"data": out}
    return out


def _composio_get(path: str, query: dict[str, str] | None = None) -> dict[str, Any]:
    cfg = _composio_cfg()
    url = COMPOSIO_API + path
    if query:
        url += "?" + urllib.parse.urlencode(query)
    return _http_json("GET", url, {
        "Content-Type": "application/json",
        "x-user-api-key": cfg["api_key"],
        "x-org-id": cfg["org_id"],
    })


def _composio_post(path: str, payload: dict[str, Any]) -> dict[str, Any]:
    cfg = _composio_cfg()
    return _http_json("POST", COMPOSIO_API + path, {
        "Content-Type": "application/json",
        "x-user-api-key": cfg["api_key"],
        "x-org-id": cfg["org_id"],
    }, body=payload)


def _active_account(kind: str) -> str:
    ent = ENTITIES[kind]
    data = _composio_get("/api/v3/connected_accounts", {
        "user_ids": ent["user_id"],
        "toolkit_slugs": ent["toolkit"],
        "statuses": "ACTIVE",
        "limit": "20",
    })
    for raw in data.get("items") or []:
        if not isinstance(raw, dict):
            continue
        if str(raw.get("status") or "") != "ACTIVE":
            continue
        tk = raw.get("toolkit") if isinstance(raw.get("toolkit"), dict) else {}
        if str(tk.get("slug") or "") != ent["toolkit"]:
            continue
        uid = str(raw.get("user_id") or "")
        if uid and uid != ent["user_id"]:
            continue
        aid = str(raw.get("id") or "")
        if aid and aid != "None":
            return aid
    return ""


def _is_write_slug(slug: str) -> bool:
    u = slug.upper()
    return any(m in u for m in WRITE_MARKERS)


def _resolve_image(path: str) -> str:
    """Return https URL as-is, or absolute host path for a workspace/local file."""
    p = (path or "").strip()
    if not p:
        raise ValueError("empty image path")
    if p.startswith("http://") or p.startswith("https://"):
        return p
    # Strip accidental data: / file:// noise from the model.
    if p.startswith("data:") or p.startswith("file://"):
        raise FileNotFoundError(f"image not found: {path[:80]}")
    candidates: list[Path] = []
    if p.startswith("/workspace/"):
        candidates.append(PHYLL_WORKSPACE / p[len("/workspace/"):])
    raw = Path(p)
    candidates.append(raw)
    if not raw.is_absolute():
        candidates.append(PHYLL_WORKSPACE / p)
        candidates.append(PHYLL_WORKSPACE / "inbox" / Path(p).name)
        candidates.append(PHYLL_WORKSPACE / "docs" / Path(p).name)
    for host in candidates:
        try:
            if host.exists() and host.is_file():
                return str(host.resolve())
        except OSError:
            continue
    raise FileNotFoundError(f"image not found: {path}")


def _is_http_url(s: str) -> bool:
    return s.startswith("http://") or s.startswith("https://")


def _guess_mime(path: Path) -> str:
    ext = path.suffix.lower()
    return {
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".png": "image/png",
        ".webp": "image/webp",
        ".gif": "image/gif",
    }.get(ext, "application/octet-stream")


def _http_multipart(
    method: str,
    url: str,
    headers: dict[str, str],
    fields: dict[str, str],
    files: list[tuple[str, Path]],
    timeout: int = 120,
) -> dict[str, Any]:
    """POST/PUT/PATCH multipart/form-data with text fields + file parts."""
    import mimetypes
    import uuid

    boundary = "----kiki2phyll" + uuid.uuid4().hex
    body = bytearray()

    def add_field(name: str, value: str) -> None:
        body.extend(f"--{boundary}\r\n".encode())
        body.extend(f'Content-Disposition: form-data; name="{name}"\r\n\r\n'.encode())
        body.extend(value.encode("utf-8"))
        body.extend(b"\r\n")

    def add_file(name: str, path: Path) -> None:
        mime = _guess_mime(path) or mimetypes.guess_type(str(path))[0] or "application/octet-stream"
        data = path.read_bytes()
        body.extend(f"--{boundary}\r\n".encode())
        body.extend(
            f'Content-Disposition: form-data; name="{name}"; filename="{path.name}"\r\n'.encode()
        )
        body.extend(f"Content-Type: {mime}\r\n\r\n".encode())
        body.extend(data)
        body.extend(b"\r\n")

    for k, v in fields.items():
        if v is None:
            continue
        add_field(k, str(v))
    for field_name, path in files:
        add_file(field_name, path)
    body.extend(f"--{boundary}--\r\n".encode())

    req = urllib.request.Request(url, data=bytes(body), method=method)
    for k, v in headers.items():
        if k.lower() == "content-type":
            continue
        req.add_header(k, v)
    req.add_header("Content-Type", f"multipart/form-data; boundary={boundary}")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as res:
            payload = res.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        err_body = e.read().decode("utf-8", errors="replace")[:500]
        raise RuntimeError(f"HTTP {e.code}: {err_body}") from e
    if not payload.strip():
        return {}
    try:
        out = json.loads(payload)
    except json.JSONDecodeError:
        return {"raw": payload[:2000]}
    if not isinstance(out, dict):
        return {"data": out}
    return out


def _public_urls_from_admin_response(result: dict[str, Any]) -> list[str]:
    data = result.get("data") if isinstance(result.get("data"), dict) else result
    urls: list[str] = []
    if isinstance(data, dict):
        for key in ("gallery_urls", "images", "image_urls"):
            raw = data.get(key)
            if isinstance(raw, list):
                for u in raw:
                    if isinstance(u, str) and _is_http_url(u):
                        urls.append(u)
        for key in ("image_url", "image", "url"):
            u = data.get(key)
            if isinstance(u, str) and _is_http_url(u):
                urls.append(u)
    # de-dupe preserve order
    seen: set[str] = set()
    out: list[str] = []
    for u in urls:
        if u not in seen:
            seen.add(u)
            out.append(u)
    return out


def _guarded(handler: Callable[..., str]) -> Callable[..., str]:
    def wrapped(args: Optional[dict] = None, **kwargs) -> str:
        if not _phyll_session_ok(**kwargs):
            return _deny()
        try:
            return handler(args or {}, **kwargs)
        except Exception as e:
            logger.exception("kiki2-phyll tool failed")
            return json.dumps({"ok": False, "error": str(e)})
    return wrapped


def handle_connection_status(args: dict, **kwargs) -> str:
    ig = _active_account("instagram")
    fb = _active_account("facebook")
    admin_url = (os.environ.get("PHYLL_ADMIN_API_URL") or "https://phyll.marcktech.africa/api/admin").rstrip("/")
    admin_token = (os.environ.get("PHYLL_ADMIN_TOKEN") or "").strip()
    out = {
        "ok": True,
        "instagram_connected": bool(ig),
        "facebook_connected": bool(fb),
        "instagram_account_id": ig,
        "facebook_account_id": fb,
        "instagram_user_id": ENTITIES["instagram"]["user_id"],
        "facebook_user_id": ENTITIES["facebook"]["user_id"],
        "ig_graph_user_id": IG_USER_ID,
        "facebook_page_id": FB_PAGE_ID,
        "shop": SHOP_URL,
        "catalog_api": CATALOG_API,
        "admin_api_configured": bool(admin_token and admin_url),
        "live_writes": _live(),
        "session": PHYLL_SESSION,
        "tools_attached": True,
    }
    return json.dumps(out)


def handle_run_action(args: dict, **kwargs) -> str:
    toolkit = str(args.get("toolkit") or "").strip().lower()
    slug = str(args.get("tool_slug") or "").strip()
    confirm = bool(args.get("confirm") is True or str(args.get("confirm")).lower() in ("1", "true", "yes"))
    args_json = args.get("arguments_json")
    if toolkit not in ENTITIES:
        raise ValueError("toolkit must be instagram or facebook")
    if not slug:
        raise ValueError("tool_slug required")
    write = _is_write_slug(slug)
    if write and not confirm:
        return json.dumps({
            "ok": True,
            "status": "preview",
            "toolkit": toolkit,
            "tool_slug": slug,
            "hint": "This would publish/change something public. Read it back; after Phyll says yes, call again with confirm=true.",
            "live_writes_enabled": _live(),
        })
    if write and not _live():
        return json.dumps({
            "ok": True,
            "status": "blocked",
            "toolkit": toolkit,
            "tool_slug": slug,
            "hint": "PHYLL_LIVE is off — not publishing.",
        })
    ca = _active_account(toolkit)
    if not ca:
        raise RuntimeError(f"{toolkit} not connected (ACTIVE)")
    call_args: dict[str, Any] = {}
    if isinstance(args_json, dict):
        call_args = args_json
    elif isinstance(args_json, str) and args_json.strip():
        call_args = json.loads(args_json)
    result = _composio_post(
        "/api/v3.1/tools/execute/" + urllib.parse.quote(slug, safe=""),
        {
            "connected_account_id": ca,
            "user_id": ENTITIES[toolkit]["user_id"],
            "arguments": call_args,
        },
    )
    return json.dumps({
        "ok": True,
        "status": "executed",
        "toolkit": toolkit,
        "tool_slug": slug,
        "result": result,
    })


def handle_products(args: dict, **kwargs) -> str:
    query = str(args.get("query") or "").strip().lower()
    category = str(args.get("category") or "").strip().lower()
    try:
        limit = int(args.get("limit") or 20)
    except (TypeError, ValueError):
        limit = 20
    limit = max(1, min(limit, 120))
    data = _http_json("GET", CATALOG_API, {"Accept": "application/json", "User-Agent": "kiki2-phyll/1"})
    products = data.get("products") or data.get("data") or []
    if not isinstance(products, list):
        products = []
    matched = []
    for p in products:
        if not isinstance(p, dict):
            continue
        name = str(p.get("name") or "")
        cat = str(p.get("category") or "")
        desc = str(p.get("description") or "")
        blob = f"{name} {cat} {desc}".lower()
        if category and category not in cat.lower():
            continue
        if query and query not in blob:
            continue
        matched.append(p)
        if len(matched) >= limit:
            break
    return json.dumps({
        "ok": True,
        "shop": SHOP_URL,
        "total_matches": len(matched),
        "products": matched,
        "free_delivery_note": data.get("free_delivery_note"),
    })


def _product_upsert(mode: str, args: dict) -> str:
    name = str(args.get("name") or "").strip()
    description = str(args.get("description") or "").strip()
    category = str(args.get("category") or "").strip()
    slug_or_id = str(args.get("slug_or_id") or "").strip()
    confirm = bool(args.get("confirm") is True or str(args.get("confirm")).lower() in ("1", "true", "yes"))
    try:
        price = int(args.get("price_kes") or 0)
    except (TypeError, ValueError):
        price = 0
    images_raw = args.get("images") or []
    if isinstance(images_raw, str):
        images_raw = [images_raw]
    resolved: list[str] = []
    for img in images_raw:
        resolved.append(_resolve_image(str(img)))
    http_urls = [u for u in resolved if _is_http_url(u)]
    local_files = [Path(u) for u in resolved if not _is_http_url(u)]
    if mode == "add":
        if not name or not description or price <= 0 or not resolved:
            raise ValueError("add requires name, description, price_kes, and images")
    slug = slug_or_id or re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")
    preview = {
        "ok": True,
        "mode": mode,
        "confirm_required": not confirm,
        "name": name,
        "slug": slug,
        "description": description,
        "price_kes": price,
        "category": category,
        "images": resolved,
        "image_http_urls": http_urls,
        "image_local_files": [str(p) for p in local_files],
        "upload_plan": (
            "multipart file upload to shop admin (images[])"
            if local_files
            else "JSON images[] with public URLs"
        ),
        "shop": SHOP_URL,
        "live_writes_enabled": _live(),
    }
    if not confirm:
        preview["status"] = "preview"
        preview["hint"] = (
            "Local photos WILL be uploaded to the shop (multipart) — Phyll does not need to host them. "
            "Read this back; after she says yes, call again with confirm=true."
            if local_files
            else "Read this back to Phyll. After she says yes, call again with confirm=true."
        )
        return json.dumps(preview)
    if not _live():
        preview["status"] = "queued_local"
        preview["hint"] = "PHYLL_LIVE is off — not writing to the shop."
        return json.dumps(preview)
    admin_url = (os.environ.get("PHYLL_ADMIN_API_URL") or "https://phyll.marcktech.africa/api/admin").rstrip("/")
    admin_token = (os.environ.get("PHYLL_ADMIN_TOKEN") or "").strip()
    if not admin_token:
        raise RuntimeError("PHYLL_ADMIN_TOKEN not configured")
    path = "/products" if mode == "add" else f"/products/{urllib.parse.quote(slug)}"
    method = "POST" if mode == "add" else "PATCH"
    headers = {
        "Authorization": f"Bearer {admin_token}",
        "Accept": "application/json",
        "User-Agent": "kiki2-phyll/1",
    }
    if local_files:
        # Shop admin accepts multipart images[] file parts and returns public CDN URLs.
        fields: dict[str, str] = {}
        if name:
            fields["name"] = name
        if description:
            fields["description"] = description
        if price > 0:
            fields["price"] = str(price)
        if category:
            fields["category"] = category
        # Keep any already-public URLs as text fields too.
        for i, u in enumerate(http_urls):
            fields[f"images[{i}]"] = u
        files = [("images[]", p) for p in local_files]
        result = _http_multipart(method, admin_url + path, headers, fields, files)
    else:
        if mode == "add" and not http_urls:
            raise ValueError("add requires at least one image URL or local file")
        payload: dict[str, Any] = {
            "name": name,
            "description": description,
            "price": price,
            "category": category,
            "images": http_urls,
        }
        result = _http_json(method, admin_url + path, {
            **headers,
            "Content-Type": "application/json",
        }, body=payload)
    public = _public_urls_from_admin_response(result)
    return json.dumps({
        "ok": True,
        "status": "live",
        "mode": mode,
        "slug": slug,
        "public_image_urls": public,
        "hint": (
            "Shop images are live public URLs now — reuse public_image_urls for Instagram/Facebook "
            "publish arguments (image_url / media URL fields)."
            if public else None
        ),
        "response": result,
        "shop": SHOP_URL,
    })


def handle_product_add(args: dict, **kwargs) -> str:
    return _product_upsert("add", args)


def handle_product_update(args: dict, **kwargs) -> str:
    if not str(args.get("slug_or_id") or "").strip():
        raise ValueError("slug_or_id required")
    return _product_upsert("update", args)


def register_tools(ctx) -> None:
    specs = [
        (
            "phyll_connection_status",
            "Check Phyll Collections Instagram + Facebook connection status (Composio) and shop wiring. Phyll session only.",
            {"type": "object", "properties": {}},
            handle_connection_status,
            "📡",
        ),
        (
            "phyll_run_action",
            "Run an Instagram/Facebook Composio action for Phyll's accounts only. For IG photo posts use tool_slug INSTAGRAM_CREATE_MEDIA_CONTAINER (image_url must be https) then the matching publish/create-post slug — never invent slugs like INSTAGRAM_LIST_TOOLS. Prefer public_image_urls from phyll_product_add. Write slugs need confirm=true after Phyll says yes.",
            {
                "type": "object",
                "properties": {
                    "toolkit": {"type": "string", "enum": ["instagram", "facebook"]},
                    "tool_slug": {
                        "type": "string",
                        "description": "Exact Composio slug, e.g. INSTAGRAM_CREATE_MEDIA_CONTAINER",
                    },
                    "arguments_json": {"type": "string", "description": "JSON object string of Composio tool arguments"},
                    "confirm": {"type": "boolean"},
                },
                "required": ["toolkit", "tool_slug"],
            },
            handle_run_action,
            "📣",
        ),
        (
            "phyll_products",
            "Search the live Phyll Collections catalogue (read-only).",
            {
                "type": "object",
                "properties": {
                    "query": {"type": "string"},
                    "category": {"type": "string"},
                    "limit": {"type": "integer"},
                },
            },
            handle_products,
            "🛍️",
        ),
        (
            "phyll_product_add",
            "Add a NEW shop product. images[] may be /workspace/... local paths OR https URLs — local files are multipart-uploaded to the shop (you do NOT need Phyll to host them). Preview confirm=false first; confirm=true only after Phyll says yes. Returned public_image_urls can be reused for IG/FB publish.",
            {
                "type": "object",
                "properties": {
                    "name": {"type": "string"},
                    "description": {"type": "string"},
                    "price_kes": {"type": "integer"},
                    "category": {"type": "string"},
                    "images": {
                        "type": "array",
                        "items": {"type": "string"},
                        "description": "Local /workspace/... paths and/or https image URLs",
                    },
                    "confirm": {"type": "boolean"},
                },
                "required": ["name", "description", "price_kes", "images"],
            },
            handle_product_add,
            "➕",
        ),
        (
            "phyll_product_update",
            "Update an EXISTING shop product by slug/id. Preview with confirm=false first.",
            {
                "type": "object",
                "properties": {
                    "slug_or_id": {"type": "string"},
                    "name": {"type": "string"},
                    "description": {"type": "string"},
                    "price_kes": {"type": "integer"},
                    "category": {"type": "string"},
                    "images": {"type": "array", "items": {"type": "string"}},
                    "confirm": {"type": "boolean"},
                },
                "required": ["slug_or_id"],
            },
            handle_product_update,
            "✏️",
        ),
    ]
    for name, desc, params, handler, emoji in specs:
        ctx.register_tool(
            name=name,
            toolset=TOOLSET,
            description=desc,
            emoji=emoji,
            schema={"name": name, "description": desc, "parameters": params},
            handler=_guarded(handler),
            check_fn=_check_fn,
        )
    logger.info("kiki2-phyll registered %d tools", len(specs))
