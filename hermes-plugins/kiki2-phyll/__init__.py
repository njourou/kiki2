"""kiki2-phyll: Hermes-native Phyll Collections social/shop tools."""

from __future__ import annotations

import importlib.util
import logging
from pathlib import Path

logger = logging.getLogger("kiki2_phyll")

__all__ = ["register", "check_requirements"]


def check_requirements() -> bool:
    return True


def _load_tools_module():
    try:
        from . import tools as tools_mod  # type: ignore
        return tools_mod
    except Exception:
        path = Path(__file__).resolve().parent / "tools.py"
        spec = importlib.util.spec_from_file_location("kiki2_phyll_tools", path)
        if spec is None or spec.loader is None:
            raise RuntimeError(f"cannot load {path}")
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        return mod


def register(ctx) -> None:
    # Non-platform user plugins must register tools from register().
    tools_mod = _load_tools_module()
    tools_mod.register_tools(ctx)
    logger.info("kiki2-phyll plugin loaded (tools registered)")
