#!/usr/bin/env bash
set -euo pipefail

cd /src
OPENCODE_API_KEY=ci-placeholder GITHUB_API_BASE=http://127.0.0.1:1 /bin/server >/tmp/e2e-server.log 2>&1 &
APP_PID=$!
cleanup() {
  kill "$APP_PID" 2>/dev/null || true
  wait "$APP_PID" 2>/dev/null || true
}
trap cleanup EXIT

ready=0
for _ in $(seq 1 80); do
  if curl -fsS http://127.0.0.1:3002/health >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.5
done
if [ "$ready" -ne 1 ]; then
  echo "e2e server failed to start" >&2
  cat /tmp/e2e-server.log >&2 || true
  exit 1
fi

cd /src/e2e
E2E_URL=http://127.0.0.1:3002 npm test
