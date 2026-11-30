#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${ENV_FILE:-$ROOT_DIR/deploy/env/.env.lan}"
if [ ! -f "$ENV_FILE" ]; then
  ENV_FILE="$ROOT_DIR/deploy/env/.env.lan.example"
fi

detect_lan_ip() {
  local candidate=""
  if command -v ip >/dev/null 2>&1; then
    candidate="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}')" || true
  fi
  if [ -z "$candidate" ] && command -v ipconfig >/dev/null 2>&1; then
    for iface in en0 en1; do
      candidate="$(ipconfig getifaddr "$iface" 2>/dev/null || true)"
      [ -n "$candidate" ] && break
    done
  fi
  if [ -z "$candidate" ] && command -v hostname >/dev/null 2>&1; then
    for ip in $(hostname -I 2>/dev/null || true); do
      case "$ip" in
        127.*|172.1[7-9].*|172.2[0-9].*|172.3[0-1].*|169.254.*|*:*) continue ;;
        *) candidate="$ip"; break ;;
      esac
    done
  fi
  case "$candidate" in
    127.*|172.1[7-9].*|172.2[0-9].*|172.3[0-1].*|169.254.*|"") echo "" ;;
    *) echo "$candidate" ;;
  esac
}

if [ -z "${LAN_HOST_IP:-}" ]; then
  LAN_HOST_IP="$(detect_lan_ip)"
  export LAN_HOST_IP
fi

echo "Using env file: $ENV_FILE"
echo "Detected LAN_HOST_IP: ${LAN_HOST_IP:-<unset: UI will prompt host confirmation>}"

DETACHED=0
for arg in "$@"; do
  case "$arg" in
    --detached|-d) DETACHED=1 ;;
  esac
done

cd "$ROOT_DIR"
if [ "$DETACHED" -eq 1 ]; then
  exec docker compose --env-file "$ENV_FILE" --profile lan up -d --build
else
  exec docker compose --env-file "$ENV_FILE" --profile lan up --build
fi
