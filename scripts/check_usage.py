#!/usr/bin/env python3
"""Check live usage and remaining credits across all configured LLM / AI providers.

Usage:
  python3 scripts/check_usage.py --from-keyvault
  python3 scripts/check_usage.py --json
  python3 scripts/check_usage.py --from-keyvault --json

Reads credentials from environment variables, or (with --from-keyvault) from
Azure Key Vault (default: dp-kv-deliverypilot). Never prints secret values.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request
from typing import Any, Dict, Optional, Tuple


DEFAULT_VAULT = "dp-kv-deliverypilot"


def kv_secret(vault: str, name: str) -> str:
    try:
        out = subprocess.check_output(
            ["az", "keyvault", "secret", "show", "--vault-name", vault, "--name", name, "--query", "value", "-o", "tsv"],
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=15,
        )
        return out.strip()
    except Exception:
        return ""


def http_json(
    url: str,
    headers: Optional[Dict[str, str]] = None,
    method: str = "GET",
    body: Optional[Dict[str, Any]] = None,
    timeout: int = 12,
) -> Tuple[int, Any, str]:
    data = json.dumps(body).encode("utf-8") if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode("utf-8", errors="replace")
            try:
                return resp.status, json.loads(raw), ""
            except Exception:
                return resp.status, None, raw[:300]
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8", errors="replace")
        try:
            return e.code, json.loads(raw), raw[:300]
        except Exception:
            return e.code, None, raw[:300]
    except Exception as e:
        return 0, None, str(e)


def check_openrouter(key: str) -> Dict[str, Any]:
    base = {
        "provider": "OpenRouter",
        "account": "openrouter.ai",
        "usage_url": "https://openrouter.ai/settings/credits",
    }
    if not key:
        return {**base, "status": "NO_KEY", "used_usd": None, "credits_left_usd": None, "note": "Set OPENROUTER_API_KEY"}
    st_k, key_data, err_k = http_json(
        "https://openrouter.ai/api/v1/key",
        headers={"Authorization": f"Bearer {key}"},
    )
    st_c, cred_data, err_c = http_json(
        "https://openrouter.ai/api/v1/credits",
        headers={"Authorization": f"Bearer {key}"},
    )
    if st_k != 200 and st_c != 200:
        return {**base, "status": f"HTTP_{st_k or st_c}", "used_usd": None, "credits_left_usd": None, "note": err_k or err_c}

    kd = (key_data or {}).get("data") or {}
    cd = (cred_data or {}).get("data") or {}
    total_credits = float(cd.get("total_credits") or 0.0)
    total_usage = float(cd.get("total_usage") or kd.get("usage") or 0.0)
    credits_left = max(0.0, total_credits - total_usage)
    key_limit = kd.get("limit")
    key_rem = kd.get("limit_remaining")
    tier = "free tier" if kd.get("is_free_tier") else "paid"
    note = f"{tier}; key limit=${key_limit} (rem=${key_rem})" if key_limit is not None else tier
    return {
        **base,
        "status": "OK",
        "used_usd": round(total_usage, 6),
        "credits_left_usd": round(credits_left, 4),
        "total_credits_usd": round(total_credits, 4),
        "key_limit_remaining_usd": key_rem,
        "note": note,
    }


def check_runpod(key: str) -> Dict[str, Any]:
    base = {
        "provider": "RunPod",
        "account": "rifaterdemsahin@gmail.com",
        "usage_url": "https://www.runpod.io/console/user/billing",
    }
    if not key:
        return {**base, "status": "NO_KEY", "used_usd": None, "credits_left_usd": None, "note": "Set RUNPOD_API_KEY"}
    st, data, err = http_json(
        "https://api.runpod.io/graphql",
        method="POST",
        headers={"Authorization": f"Bearer {key}", "Content-Type": "application/json"},
        body={"query": "query { myself { email clientBalance currentSpendPerHr } }"},
    )
    if st != 200 or not data or "data" not in data or not data["data"].get("myself"):
        return {**base, "status": f"HTTP_{st}", "used_usd": None, "credits_left_usd": None, "note": err or str(data)}
    me = data["data"]["myself"]
    bal = float(me.get("clientBalance") or 0.0)
    sph = float(me.get("currentSpendPerHr") or 0.0)
    return {
        **base,
        "account": me.get("email") or base["account"],
        "status": "OK",
        "used_usd": None,
        "credits_left_usd": round(bal, 4),
        "spend_per_hr_usd": round(sph, 4),
        "note": f"currentSpendPerHr=${sph:.4f}/hr",
    }


def check_fal(key: str, source_name: str = "FAL_API_KEY") -> Dict[str, Any]:
    base = {
        "provider": "fal.ai",
        "account": "fal.ai",
        "usage_url": "https://fal.ai/dashboard/billing",
    }
    if not key:
        return {**base, "status": "NO_KEY", "used_usd": None, "credits_left_usd": None, "note": "Set FAL_API_KEY (BILLING/READONLY preset)"}
    st, data, err = http_json(
        "https://api.fal.ai/v1/account/billing?expand=credits",
        headers={"Authorization": f"Key {key}"},
    )
    if st == 200 and isinstance(data, dict):
        creds = data.get("credits") or {}
        bal = creds.get("current_balance")
        return {
            **base,
            "account": data.get("username") or base["account"],
            "status": "OK",
            "used_usd": None,
            "credits_left_usd": round(float(bal), 4) if bal is not None else None,
            "note": f"source={source_name}",
        }
    if st == 403:
        return {**base, "status": "MISSING_SCOPE", "used_usd": None, "credits_left_usd": None, "note": f"{source_name} lacks billing:usage:read (create BILLING/READONLY key)"}
    return {**base, "status": f"HTTP_{st}", "used_usd": None, "credits_left_usd": None, "note": f"{source_name}: {err}"}


def check_deepinfra(key: str) -> Dict[str, Any]:
    base = {
        "provider": "DeepInfra",
        "account": "info@pexabo.com",
        "usage_url": "https://deepinfra.com/dash/account",
    }
    if not key:
        return {**base, "status": "NO_KEY", "used_usd": None, "credits_left_usd": None, "note": "Set DEEPINFRA_API_KEY (with billing:read scope)"}
    st, data, err = http_json(
        "https://api.deepinfra.com/payment/usage?from=current",
        headers={"Authorization": f"Bearer {key}"},
    )
    if st == 200 and isinstance(data, dict):
        total = data.get("total") or data.get("total_cost")
        return {
            **base,
            "status": "OK",
            "used_usd": round(float(total), 4) if isinstance(total, (int, float)) else None,
            "credits_left_usd": None,
            "note": "live billing/usage",
        }
    if st == 403:
        return {**base, "status": "MISSING_SCOPE", "used_usd": None, "credits_left_usd": None, "note": "Key missing 'billing:read' scope"}
    return {**base, "status": f"HTTP_{st}", "used_usd": None, "credits_left_usd": None, "note": err}


def check_claude(key: str) -> Dict[str, Any]:
    return {
        "provider": "Claude (Anthropic)",
        "account": "info@pexabo.com",
        "usage_url": "https://console.anthropic.com/settings/usage",
        "status": "MANUAL_OR_ADMIN_KEY" if key else "NO_KEY",
        "used_usd": None,
        "credits_left_usd": None,
        "note": "Usage API requires sk-ant-admin... key; check console manually",
    }


def check_gemini(key: str) -> Dict[str, Any]:
    return {
        "provider": "Gemini (Google)",
        "account": "rifaterdemsahin@gmail.com",
        "usage_url": "https://aistudio.google.com/usage",
        "status": "MANUAL_OR_GCP_BILLING" if key else "NO_KEY",
        "used_usd": None,
        "credits_left_usd": None,
        "note": "No usage endpoint on AI Studio key; check AI Studio / GCP Billing",
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="Check LLM/AI provider usage and remaining credits.")
    ap.add_argument("--from-keyvault", action="store_true", help="Load missing keys from Azure Key Vault")
    ap.add_argument("--vault", default=DEFAULT_VAULT, help=f"Azure Key Vault name (default: {DEFAULT_VAULT})")
    ap.add_argument("--json", action="store_true", help="Output JSON")
    args = ap.parse_args()

    def get_key(env_name: str, kv_names: list[str]) -> Tuple[str, str]:
        if args.from_keyvault:
            for nm in kv_names:
                v = kv_secret(args.vault, nm)
                if v:
                    return v, f"kv:{nm}"
        val = os.environ.get(env_name, "").strip()
        if val:
            return val, f"env:{env_name}"
        return "", ""

    or_key, _ = get_key("OPENROUTER_API_KEY", ["openrouter-api-key"])
    rp_key, _ = get_key("RUNPOD_API_KEY", ["runpod-api-key"])
    di_key, _ = get_key("DEEPINFRA_API_KEY", ["deepinfra-api-key", "deepinfra-api-token"])
    cl_key, _ = get_key("ANTHROPIC_API_KEY", ["ANTHROPIC-API-KEY"])
    gm_key, _ = get_key("GEMINI_API_KEY", ["GEMINI-API-KEY-PRIMARY"])

    # Try fal keys in order until one succeeds (or report the best error)
    fal_res = None
    env_fal = os.environ.get("FAL_API_KEY", "").strip() or os.environ.get("FAL_KEY", "").strip()
    if env_fal:
        fal_res = check_fal(env_fal, "env:FAL_API_KEY")
    elif args.from_keyvault:
        for nm in ["FAL-API-KEY", "FAL-AI-KEY", "fal-key", "fal-key-liquidation"]:
            fk = kv_secret(args.vault, nm)
            if not fk:
                continue
            r = check_fal(fk, f"kv:{nm}")
            fal_res = r
            if r["status"] == "OK":
                break
    if fal_res is None:
        fal_res = check_fal("", "")

    results = [
        check_gemini(gm_key),
        check_claude(cl_key),
        check_deepinfra(di_key),
        check_openrouter(or_key),
        fal_res,
        check_runpod(rp_key),
    ]

    if args.json:
        print(json.dumps({"results": results}, indent=2))
        return 0

    print(f"{'PROVIDER':<20} {'ACCOUNT':<28} {'STATUS':<22} {'USED':>10} {'CREDITS LEFT':>13}  NOTE")
    print("-" * 125)
    for r in results:
        used = f"${r['used_usd']:.4f}" if r["used_usd"] is not None else "-"
        left = f"${r['credits_left_usd']:.4f}" if r["credits_left_usd"] is not None else "-"
        print(f"{r['provider']:<20} {r['account']:<28} {r['status']:<22} {used:>10} {left:>13}  {r['note']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
