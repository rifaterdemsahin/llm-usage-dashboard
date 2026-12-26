#!/usr/bin/env bash
# Open provider usage/billing pages via Vercel agent-browser (or fallback to Google Chrome)
# using your existing logged-in browser session — never reads or passes passwords.
#
# Usage:
#   ./scripts/browser_check.sh              # snapshot all pages with agent-browser if installed
#   ./scripts/browser_check.sh --open       # open all pages in Google Chrome for one-time login
#
# Install Vercel agent-browser once if desired:
#   npm install -g agent-browser && agent-browser install
set -euo pipefail

URLS=(
  "https://aistudio.google.com/usage"
  "https://console.anthropic.com/settings/usage"
  "https://deepinfra.com/dash/usage"
  "https://openrouter.ai/settings/credits"
  "https://fal.ai/dashboard/billing"
  "https://www.runpod.io/console/user/billing"
  "https://gateway.rifaterdemsahin.com"
  "https://console.hetzner.cloud/"
)

if [[ "${1:-}" == "--open" ]] || ! command -v agent-browser >/dev/null 2>&1; then
  if ! command -v agent-browser >/dev/null 2>&1 && [[ "${1:-}" != "--open" ]]; then
    echo "NOTE: 'agent-browser' is not installed (npm i -g agent-browser && agent-browser install)."
    echo "Opening all provider billing pages in Google Chrome instead..."
  fi
  open -a "Google Chrome" "${URLS[@]}"
  exit 0
fi

# When agent-browser IS installed, reuse a persistent profile so you only log in once.
PROFILE_DIR="${AGENT_BROWSER_PROFILE:-$HOME/.agent-browser-llm-usage}"
mkdir -p "$PROFILE_DIR"

for url in "${URLS[@]}"; do
  echo "=== $url ==="
  agent-browser --profile "$PROFILE_DIR" open "$url"
  agent-browser --profile "$PROFILE_DIR" wait --load networkidle || true
  agent-browser --profile "$PROFILE_DIR" snapshot -i | head -n 40 || true
  echo ""
done
