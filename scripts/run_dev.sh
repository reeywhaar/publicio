#!/bin/sh
# Runs publicio in Docker, built from this checkout, against a stand-in for Instagram. What it keeps
# is in private/demo/data from one run to the next, and a browser signed in stays signed in. Ctrl-C
# stops it. See dev/README.md.
#
#   ./scripts/run_dev.sh              on http://localhost:8080
#   ./scripts/run_dev.sh --fresh      without what earlier runs kept: no users, accounts or posts
#
# Where it is opened is DEV_URL in .env.dev, which is yours and not the repository's; see
# .env.dev.example. The environment overrides it: DEV_URL=http://localhost:9090 ./scripts/run_dev.sh
set -eu

cd "$(dirname "$0")/.."
# Each KEY=value line of .env.dev, unless the environment has KEY already: what is set when
# running it wins, as with any default. Comments and blank lines are skipped.
if [ -f .env.dev ]; then
  while IFS='=' read -r key value || [ -n "$key" ]; do
    case "$key" in '' | \#* | *[!A-Za-z0-9_]*) continue ;; esac
    eval "[ -n \"\${$key+set}\" ]" || export "$key=$value"
  done <.env.dev
fi
# Served on the address's own port, 80 or 443 when it names none, unless DEV_PORT says another:
# a proxy in front, answering at the address, passing to that port.
url="${DEV_URL:-http://publicio.localhost:3024}"
if [ -z "${DEV_PORT:-}" ]; then
  at=${url#*://}
  at=${at%%/*}
  case "$at" in
  *:*) DEV_PORT=${at##*:} ;;
  *) case "$url" in https://*) DEV_PORT=443 ;; *) DEV_PORT=80 ;; esac ;;
  esac
fi
export DEV_URL="$url" DEV_PORT
compose() { docker compose -f docker-compose.dev.yml "$@"; }

logs=""
stop() {
  trap - EXIT INT TERM
  [ -n "$logs" ] && kill "$logs" 2>/dev/null
  echo
  echo "Stopping publicio…"
  compose down --remove-orphans >/dev/null 2>&1 || true
}
trap stop EXIT INT TERM

# Anything left from a run that was not stopped goes first, and with --fresh what runs kept too.
data=private/demo/data
compose down --remove-orphans >/dev/null 2>&1 || true
if [ "${1:-}" = "--fresh" ]; then
  rm -rf "$data"
fi
# Made here rather than by Docker, which would make it as root on Linux.
mkdir -p "$data"
# Healthy is publicio answering its own health check, which the image runs: two minutes is a
# cold build's worth and more.
compose up --build --detach --wait --wait-timeout 120

echo
echo "Ready: $url"
# Every start with nobody able to sign in logs a new link, and the one before stops working.
link=$(compose logs --no-log-prefix publicio | awk -F'"link":"' 'NF > 1 { split($2, a, "\""); l = a[1] } END { print l }')
if [ -n "$link" ]; then
  echo "Nobody can sign in yet. Open this to make the first user:"
  echo "  $link"
else
  echo "Locked out: docker compose -f docker-compose.dev.yml exec publicio publicio user reset <username>"
fi
echo
# In the background and waited for, so a signal ends the wait at once and everything goes down.
compose logs --follow --no-log-prefix --since 1s publicio &
logs=$!
wait "$logs"
