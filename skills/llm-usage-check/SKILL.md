---
name: llm-usage-check
description: Pull the latest LLM Usage Dashboard version, check live usage and leftover credits across Gemini, Claude, DeepInfra, OpenRouter, fal.ai, and RunPod, scan email for additional AI subscriptions, and redeploy to Fly.io.
---

# LLM Usage Check & Latest Version Skill

Run this workflow whenever you want the latest version of the dashboard, fresh credit balances across all providers, or a scan of your email for other AI platforms.

## 1. Sync latest repository version

```bash
git pull origin main
```

## 2. Check live usage & remaining credits (all 6 providers)

Pulls keys from environment variables or Azure Key Vault (`dp-kv-deliverypilot`) without printing any secret values:

```bash
python3 scripts/check_usage.py --from-keyvault
```

For machine-readable JSON:

```bash
python3 scripts/check_usage.py --from-keyvault --json
```

What each provider reports:
- **Gemini** (`rifaterdemsahin@gmail.com`): manual / GCP Billing & Monitoring (AI Studio key has no usage endpoint)
- **Claude** (`info@pexabo.com`): manual / requires `sk-ant-admin...` key
- **DeepInfra** (`info@pexabo.com`): live when key has `billing:read` scope (`https://deepinfra.com/dash/account`)
- **OpenRouter**: live spend + key limit + remaining account credits (`GET /api/v1/key` & `/api/v1/credits`)
- **fal.ai**: live remaining credit balance when key has `billing:usage:read` (`BILLING` / `READONLY` preset)
- **RunPod** (`rifaterdemsahin@gmail.com`): live `clientBalance` (credits remaining) & `currentSpendPerHr`

Additional systems in the stack to keep track of:
- **Muse**
- **Nod**
- **n8n** (workflow automation)
- **Hetzner** (server hosting & billing — `https://console.hetzner.cloud/`)
- **Hermes** (agent runtime)
- **LLM Gateway** (`https://gateway.rifaterdemsahin.com`)

## 2b. Check console pages via Vercel agent-browser (session-based, no passwords)

If you want to capture numbers from consoles without billing APIs (Gemini, Claude, DeepInfra, fal.ai, Hetzner, LLM Gateway):

```bash
# Optional one-time install:
npm install -g agent-browser && agent-browser install

# Run with persistent profile (log in once manually, then snapshots reuse the session):
./scripts/browser_check.sh

# Or open all billing pages directly in Google Chrome:
./scripts/browser_check.sh --open
```

## 3. Scan email (read-only) for other AI systems

```bash
# Gmail API via OAuth refresh token in Key Vault:
python3 scripts/scan_email_ai_systems.py --gmail-oauth --from-keyvault

# Or scan an exported .mbox / .eml folder:
python3 scripts/scan_email_ai_systems.py --mbox ~/Downloads/AllMail.mbox
```

## 4. Build, run locally (port 30080), and verify

```bash
go vet ./... && go build -o /tmp/llmdash .
```

Open `http://localhost:30080` in Google Chrome (`open -a "Google Chrome" http://localhost:30080`).

## 5. Redeploy to Fly.io

```bash
fly deploy --remote-only
curl -s https://llm-usage-dashboard.fly.dev/healthz
curl -s https://llm-usage-dashboard.fly.dev/api/config
```

Then open `https://llm-usage-dashboard.fly.dev/` in Google Chrome.
