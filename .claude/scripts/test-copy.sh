#!/bin/bash
# A throwaway copy of Dogear in Docker, for this Mac and phones on the same Wi-Fi.
#   test-copy.sh start [--no-ai]   build the working tree and start with empty data
#   test-copy.sh stop              remove the container and its data
# GEMINI_MODEL=<name> tries another model. PORT=<port> changes 8080.
# DOGEAR_LANGUAGE=en starts in English instead of Polish.
# Imports need a line GEMINI_API_KEY=<key> in .env. Works on macOS only.
set -euo pipefail
cd "$(dirname "$0")/../.."
name=dogear-test
port="${PORT:-8080}"

stop() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker volume rm "$name" >/dev/null 2>&1 || true
}

case "${1:-}" in
start)
  if docker container inspect "$name" >/dev/null 2>&1; then
    echo "$name exists already. Stop it first: its data will be deleted." >&2
    exit 1
  fi
  iface="$(route -n get default | awk '/interface:/ {print $2}')"
  ip="$(ipconfig getifaddr "$iface")"
  key=""
  if [ "${2:-}" != "--no-ai" ]; then
    key="$(sed -n 's/^GEMINI_API_KEY=//p' .env 2>/dev/null | tr -d "\"'")"
    [ -n "$key" ] || { echo "No GEMINI_API_KEY in .env. Add it or use --no-ai." >&2; exit 1; }
  fi
  # Browsers keep styles for as long as the version stays the same.
  docker build -q --build-arg VERSION="test-$(date +%m%d%H%M%S)" -t dogear:test . >/dev/null
  # The key goes through the environment, so that it is in no command line. If the
  # port is taken, Docker leaves a container behind that has the key.
  if ! DOGEAR_GEMINI_API_KEY="$key" docker run -d --name "$name" -p "$port:8443" -v "$name:/data" \
    -e DOGEAR_GEMINI_API_KEY -e DOGEAR_GEMINI_MODEL="${GEMINI_MODEL:-}" \
    -e DOGEAR_DOMAIN="$ip" -e DOGEAR_TLS=false -e DOGEAR_LANGUAGE="${DOGEAR_LANGUAGE:-pl}" \
    -e TZ="$(readlink /etc/localtime | sed 's|.*/zoneinfo/||')" dogear:test >/dev/null; then
    stop
    exit 1
  fi
  url="http://$ip:$port"
  if ! curl -fsS --retry 20 --retry-delay 1 --retry-all-errors -o /dev/null "$url/" 2>/dev/null; then
    docker logs --tail 20 "$name" >&2
    stop
    exit 1
  fi
  echo "$url"
  ;;
stop) stop ;;
*) sed -n '2,7s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
