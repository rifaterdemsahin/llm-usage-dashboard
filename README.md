# LLM Usage Dashboard

Track your **Gemini**, **Claude**, and **DeepInfra** usage in one visual dashboard.
Log in with **Microsoft Entra ID (Azure)** as `info@deliverypilot.net` and your spend, requests, and token charts are right there.

🌐 **Live (Fly.io):** https://llm-usage-dashboard.fly.dev/

![status](https://img.shields.io/badge/deploy-fly.io-8b5cf6) ![backend](https://img.shields.io/badge/backend-Go-00ADD8) ![db](https://img.shields.io/badge/store-MongoDB%20Atlas-47A248)

---

## 🔗 Links

- **Live app:** https://llm-usage-dashboard.fly.dev/
- **Manual checks (all 6 providers):** https://llm-usage-dashboard.fly.dev/checks
- **Consolidate estimator (maxed-out 3 × £20 + harness → DeepSeek/DeepInfra):** https://llm-usage-dashboard.fly.dev/consolidate
- **Gemini vs DeepInfra (SWE scores + $60/$100 package comparison):** https://llm-usage-dashboard.fly.dev/gemini-vs-deepinfra
- **Errors &amp; scopes:** https://llm-usage-dashboard.fly.dev/errors
- **MongoDB config:** https://llm-usage-dashboard.fly.dev/mongo
- **Health check:** https://llm-usage-dashboard.fly.dev/healthz
- **Fly.io dashboard:** https://fly.io/apps/llm-usage-dashboard/monitoring
- **GitHub repo:** https://github.com/rifaterdemsahin/llm-usage-dashboard

### Provider Accounts &amp; Usage Links

| Provider | Account | Usage / Billing Link | Status |
|----------|---------|----------------------|--------|
| **Gemini (Google)** | `rifaterdemsahin@gmail.com` | https://aistudio.google.com/usage · https://console.cloud.google.com/billing | Manual / GCP Billing |
| **Claude (Anthropic)** | `info@pexabo.com` | https://console.anthropic.com/settings/usage · https://console.anthropic.com/settings/cost | Manual / Admin key |
| **DeepInfra** | `info@pexabo.com` | https://deepinfra.com/dash/account · https://deepinfra.com/dash/usage · https://deepinfra.com/dash/api_keys | Live with `billing:read` scope |
| **OpenRouter** | `openrouter.ai` | https://openrouter.ai/settings/credits · https://openrouter.ai/activity · https://openrouter.ai/settings/keys | Live (`/api/v1/credits`) |
| **fal.ai** | `fal.ai` | https://fal.ai/dashboard/billing · https://fal.ai/dashboard/keys | Live with `BILLING`/`READONLY` key |
| **RunPod** | `rifaterdemsahin@gmail.com` | https://www.runpod.io/console/user/billing · https://www.runpod.io/console/user/settings | Live (`clientBalance` GraphQL) |

### Additional AI, Automation &amp; Infrastructure Systems

| System | Role / Notes | Link |
|--------|--------------|------|
| **Muse** | AI tool / workspace in active use | Check billing in Muse account |
| **Nod** | AI tool / assistant in active use | Check billing in Nod account |
| **n8n** | Workflow automation invoking LLM/AI nodes | Self-hosted / cloud instance |
| **Hetzner** | Cloud server hosting &amp; infrastructure billing | https://console.hetzner.cloud/ |
| **Hermes** | Agent runtime consuming LLM APIs | Check Hermes host/logs |
| **LLM Gateway** | Central LLM routing &amp; proxy | https://gateway.rifaterdemsahin.com |

### Automation Scripts &amp; Skill

- **Reusable skill (get latest version + check all credits + deploy):** [skills/llm-usage-check/SKILL.md](skills/llm-usage-check/SKILL.md)
- **Live usage &amp; credits checker:** `python3 scripts/check_usage.py --from-keyvault` ([scripts/check_usage.py](scripts/check_usage.py))
- **Browser console checker (Vercel `agent-browser` or Chrome):** `./scripts/browser_check.sh` ([scripts/browser_check.sh](scripts/browser_check.sh))
- **Email scanner (discover other AI subscriptions):** `python3 scripts/scan_email_ai_systems.py --gmail-oauth --from-keyvault` ([scripts/scan_email_ai_systems.py](scripts/scan_email_ai_systems.py))

---

## What it does

- 🔐 **Azure Entra ID SSO** restricted to `info@deliverypilot.net` (with optional password fallback); a signed **HttpOnly cookie** keeps you signed in.
- 📊 **Visual dashboard** — summary cards, 14-day spend line chart, cost-share doughnut, and token bar chart (Chart.js).
- ☁️ **Credentials stored in MongoDB Atlas** — your provider API keys and usage numbers persist server-side per user.
- 🔄 **Live usage pull** — DeepInfra usage is fetched **server-side** using a key with the `billing:read` scope.
- ✍️ **Manual entry** for Gemini &amp; Claude (and DeepInfra if the key lacks `billing:read`).

## Architecture

| Layer | Tech |
|-------|------|
| Frontend | Single `index.html` (vanilla JS + Chart.js via CDN), embedded into the Go binary |
| Backend | Go (`net/http`), serves the page + JSON API |
| Auth | HMAC-signed session cookie; credentials checked against secrets |
| Storage | MongoDB Atlas (`MONGODB_URI`); in-memory fallback if unset |
| Hosting | Fly.io (Docker, distroless image) |

### API

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/api/login` | POST | Validate credentials, set session cookie |
| `/api/logout` | POST | Clear session cookie |
| `/api/me` | GET | Return current user if cookie is valid |
| `/api/settings` | GET/POST | Load/save the user's settings from MongoDB Atlas |
| `/api/usage` | GET | Pull live usage server-side using stored credentials |
| `/healthz` | GET | Health check |

## Configuration (secrets)

Set via Fly secrets (the deployment's "vault") — never committed to the repo:

| Secret | Description |
|--------|-------------|
| `DASH_USER` | Login username |
| `DASH_PASS` | Login password |
| `SESSION_SECRET` | Random key used to sign session cookies |
| `MONGODB_URI` | MongoDB Atlas connection string (`mongodb+srv://...`) |
| `MONGODB_DB` | (optional) database name, defaults to `llmdash` |

```bash
fly secrets set \
  DASH_USER='you@example.com' \
  DASH_PASS='your-password' \
  SESSION_SECRET="$(openssl rand -base64 32)" \
  MONGODB_URI='mongodb+srv://user:pass@cluster.xxxxx.mongodb.net/?retryWrites=true&w=majority'
```

## Run locally

```bash
DASH_USER='you@example.com' \
DASH_PASS='your-password' \
SESSION_SECRET='dev-secret' \
MONGODB_URI='mongodb+srv://...' \   # optional; omit to use the in-memory store
go run .
# open http://localhost:8080
```

## Deploy

```bash
fly deploy
```

The frontend is embedded into the binary via `go:embed`, so the deployed image is a single ~3 MB static binary on a distroless base.

## Security notes

- The login is a single shared account intended for personal use. Credentials live only in Fly secrets.
- Session cookies are `HttpOnly`, `Secure` (over HTTPS), and `SameSite=Lax`.
- Provider API keys are stored in **your** MongoDB Atlas database. Treat that cluster's access accordingly.
