#!/usr/bin/env python3
"""Scan email (read-only) to discover AI/LLM platforms you already have accounts or billing with.

Supported modes:
  1. Gmail API via OAuth refresh token (env vars or Azure Key Vault):
       python3 scripts/scan_email_ai_systems.py --gmail-oauth --from-keyvault
  2. Generic IMAP (read-only):
       IMAP_HOST=imap.gmail.com IMAP_USER=you@gmail.com IMAP_PASS=... python3 scripts/scan_email_ai_systems.py --imap
  3. Local MBOX export:
       python3 scripts/scan_email_ai_systems.py --mbox ~/Downloads/AllMail.mbox
  4. Directory of .eml files:
       python3 scripts/scan_email_ai_systems.py --eml-dir ~/Downloads/emails

Privacy:
  Only reads message headers (From, Subject, Date) and prints provider counts.
  Never prints passwords, tokens, or message bodies.
"""
from __future__ import annotations

import argparse
import collections
import email
import imaplib
import json
import mailbox
import os
import pathlib
import subprocess
import sys
import urllib.parse
import urllib.request
from typing import Dict, Iterable, List, Tuple


DEFAULT_VAULT = "dp-kv-deliverypilot"

AI_PROVIDERS: Dict[str, List[str]] = {
    "OpenAI / ChatGPT": ["openai.com", "chatgpt"],
    "Anthropic / Claude": ["anthropic.com", "claude.ai"],
    "Google AI / Gemini": ["aistudio.google.com", "gemini", "generativelanguage"],
    "DeepInfra": ["deepinfra.com"],
    "OpenRouter": ["openrouter.ai"],
    "fal.ai": ["fal.ai"],
    "RunPod": ["runpod.io"],
    "Replicate": ["replicate.com"],
    "Together AI": ["together.ai", "together.xyz"],
    "Fireworks AI": ["fireworks.ai"],
    "Groq": ["groq.com"],
    "Mistral AI": ["mistral.ai"],
    "Cohere": ["cohere.com", "cohere.ai"],
    "Perplexity": ["perplexity.ai"],
    "ElevenLabs": ["elevenlabs.io"],
    "Hugging Face": ["huggingface.co"],
    "Cursor": ["cursor.com", "cursor.sh"],
    "xAI / Grok": ["x.ai", "grok"],
    "Midjourney": ["midjourney.com"],
    "Runway": ["runwayml.com"],
    "MiniMax": ["minimaxi.com", "minimax.io"],
    "DeepSeek": ["deepseek.com"],
    "SiliconFlow": ["siliconflow.com", "siliconflow.cn"],
    "Venice AI": ["venice.ai"],
    "Modal": ["modal.com"],
    "Lambda Labs": ["lambdalabs.com"],
    "Vast.ai": ["vast.ai"],
    "GitHub Copilot": ["github.com"],
}

BILLING_KEYWORDS = ("invoice", "receipt", "billing", "payment", "credit", "subscription", "welcome", "api key", "usage", "plan")


def kv_secret(vault: str, name: str) -> str:
    try:
        return subprocess.check_output(
            ["az", "keyvault", "secret", "show", "--vault-name", vault, "--name", name, "--query", "value", "-o", "tsv"],
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=15,
        ).strip()
    except Exception:
        return ""


def match_headers(headers: Iterable[Tuple[str, str, str]]) -> Dict[str, dict]:
    found: Dict[str, dict] = {}
    for frm, subj, dt in headers:
        hay = f"{frm} {subj}".lower()
        for provider, needles in AI_PROVIDERS.items():
            if not any(n in hay for n in needles):
                continue
            if provider == "GitHub Copilot" and "copilot" not in hay:
                continue
            entry = found.setdefault(provider, {"count": 0, "billing_hits": 0, "latest_subject": "", "latest_date": "", "sample_from": frm})
            entry["count"] += 1
            if any(k in hay for k in BILLING_KEYWORDS):
                entry["billing_hits"] += 1
            if not entry["latest_date"] or dt > entry["latest_date"]:
                entry["latest_date"] = dt
                entry["latest_subject"] = (subj or "")[:90]
                entry["sample_from"] = (frm or "")[:70]
    return found


def scan_mbox(path: str) -> List[Tuple[str, str, str]]:
    out = []
    mbox = mailbox.mbox(path)
    for msg in mbox:
        out.append((str(msg.get("From", "")), str(msg.get("Subject", "")), str(msg.get("Date", ""))))
    return out


def scan_eml_dir(directory: str) -> List[Tuple[str, str, str]]:
    out = []
    for p in pathlib.Path(directory).rglob("*.eml"):
        with p.open("rb") as f:
            msg = email.message_from_binary_file(f)
        out.append((str(msg.get("From", "")), str(msg.get("Subject", "")), str(msg.get("Date", ""))))
    return out


def scan_imap(host: str, user: str, password: str, folder: str, limit: int) -> List[Tuple[str, str, str]]:
    out = []
    with imaplib.IMAP4_SSL(host) as imap:
        imap.login(user, password)
        imap.select(folder, readonly=True)
        _, data = imap.search(None, "ALL")
        ids = data[0].split()
        if limit > 0:
            ids = ids[-limit:]
        for mid in ids:
            _, msg_data = imap.fetch(mid, "(BODY.PEEK[HEADER.FIELDS (FROM SUBJECT DATE)])")
            if not msg_data or not isinstance(msg_data[0], tuple):
                continue
            msg = email.message_from_bytes(msg_data[0][1])
            out.append((str(msg.get("From", "")), str(msg.get("Subject", "")), str(msg.get("Date", ""))))
    return out


def scan_gmail_oauth(client_id: str, client_secret: str, refresh_token: str, limit: int) -> List[Tuple[str, str, str]]:
    # Exchange refresh token for short-lived access token
    token_data = urllib.parse.urlencode({
        "client_id": client_id,
        "client_secret": client_secret,
        "refresh_token": refresh_token,
        "grant_type": "refresh_token",
    }).encode("utf-8")
    req = urllib.request.Request("https://oauth2.googleapis.com/token", data=token_data, method="POST")
    with urllib.request.urlopen(req, timeout=15) as resp:
        access_token = json.loads(resp.read().decode("utf-8"))["access_token"]

    headers = {"Authorization": f"Bearer {access_token}"}
    q = urllib.parse.quote(
        "openai OR anthropic OR claude OR gemini OR deepinfra OR openrouter OR fal.ai OR runpod "
        "OR replicate OR together.ai OR fireworks OR groq OR mistral OR elevenlabs OR perplexity "
        "OR cursor OR deepseek OR huggingface OR midjourney OR runwayml"
    )
    list_url = f"https://gmail.googleapis.com/gmail/v1/users/me/messages?q={q}&maxResults={min(limit, 500)}"
    req = urllib.request.Request(list_url, headers=headers)
    with urllib.request.urlopen(req, timeout=20) as resp:
        listing = json.loads(resp.read().decode("utf-8"))

    out = []
    for item in listing.get("messages", []):
        msg_url = (
            f"https://gmail.googleapis.com/gmail/v1/users/me/messages/{item['id']}"
            "?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=Date"
        )
        mreq = urllib.request.Request(msg_url, headers=headers)
        with urllib.request.urlopen(mreq, timeout=15) as mresp:
            mdata = json.loads(mresp.read().decode("utf-8"))
        hdrs = {h["name"].lower(): h["value"] for h in mdata.get("payload", {}).get("headers", [])}
        out.append((hdrs.get("from", ""), hdrs.get("subject", ""), hdrs.get("date", "")))
    return out


def main() -> int:
    ap = argparse.ArgumentParser(description="Scan emails (read-only) for AI/LLM provider accounts & billing.")
    src = ap.add_mutually_exclusive_group(required=True)
    src.add_argument("--gmail-oauth", action="store_true", help="Scan Gmail API using OAuth refresh token")
    src.add_argument("--imap", action="store_true", help="Scan IMAP mailbox using IMAP_HOST/IMAP_USER/IMAP_PASS")
    src.add_argument("--mbox", help="Path to local .mbox file")
    src.add_argument("--eml-dir", help="Directory containing .eml files")

    ap.add_argument("--from-keyvault", action="store_true", help="Load Gmail OAuth credentials from Azure Key Vault")
    ap.add_argument("--vault", default=DEFAULT_VAULT, help=f"Azure Key Vault name (default: {DEFAULT_VAULT})")
    ap.add_argument("--folder", default="INBOX", help="IMAP folder (default: INBOX)")
    ap.add_argument("--limit", type=int, default=200, help="Max messages to inspect (default: 200)")
    ap.add_argument("--json", action="store_true", help="Output JSON")
    args = ap.parse_args()

    try:
        if args.mbox:
            hdrs = scan_mbox(args.mbox)
        elif args.eml_dir:
            hdrs = scan_eml_dir(args.eml_dir)
        elif args.imap:
            host = os.environ.get("IMAP_HOST", "imap.gmail.com")
            user = os.environ.get("IMAP_USER", "")
            pw = os.environ.get("IMAP_PASS", "")
            if not user or not pw:
                print("ERROR: Set IMAP_USER and IMAP_PASS environment variables.", file=sys.stderr)
                return 2
            hdrs = scan_imap(host, user, pw, args.folder, args.limit)
        else:
            cid = os.environ.get("GMAIL_OAUTH_CLIENT_ID") or (kv_secret(args.vault, "GMAIL-OAUTH-CLIENT-ID") if args.from_keyvault else "")
            csec = os.environ.get("GMAIL_OAUTH_CLIENT_SECRET") or (kv_secret(args.vault, "GMAIL-OAUTH-CLIENT-SECRET") if args.from_keyvault else "")
            rtok = os.environ.get("GMAIL_OAUTH_REFRESH_TOKEN") or (kv_secret(args.vault, "GMAIL-OAUTH-REFRESH-TOKEN") if args.from_keyvault else "")
            if not (cid and csec and rtok):
                print("ERROR: Missing GMAIL_OAUTH_CLIENT_ID / CLIENT_SECRET / REFRESH_TOKEN (try --from-keyvault).", file=sys.stderr)
                return 2
            hdrs = scan_gmail_oauth(cid, csec, rtok, args.limit)
    except Exception as e:
        print(f"ERROR scanning email: {e}", file=sys.stderr)
        return 1

    found = match_headers(hdrs)
    ordered = collections.OrderedDict(sorted(found.items(), key=lambda kv: (-kv[1]["count"], kv[0])))

    if args.json:
        print(json.dumps({"scanned_messages": len(hdrs), "providers": ordered}, indent=2))
        return 0

    print(f"Scanned {len(hdrs)} message headers. Discovered {len(ordered)} AI/LLM providers:\n")
    print(f"{'PROVIDER':<22} {'MSGS':>5} {'BILLING':>8}  LATEST SUBJECT")
    print("-" * 100)
    for name, info in ordered.items():
        print(f"{name:<22} {info['count']:>5} {info['billing_hits']:>8}  {info['latest_subject']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
