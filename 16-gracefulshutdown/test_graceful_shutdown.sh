#!/usr/bin/env bash
set -euo pipefail

: "${TEST_DB_DSN:?TEST_DB_DSN environment variable must be set}"

BASE_URL="http://localhost:8080"
BIN_PATH="./tmp_app_test"

cleanup() {
  rm -f "$BIN_PATH" /tmp/slow_status.txt /tmp/slow_exit.txt
  if [[ -n "${APP_PID:-}" ]] && kill -0 "$APP_PID" 2>/dev/null; then
    kill -9 "$APP_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

echo "1. Building application..."
go build -o "$BIN_PATH" ./cmd/main.go

echo "2. Starting server..."
"$BIN_PATH" &
APP_PID=$!

# Wait up to 5s for the server to become ready
STATUS=""
for i in {1..50}; do
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/readyz" || true)
  if [[ "$STATUS" == "200" ]]; then
    break
  fi
  sleep 0.1
done

if [[ "$STATUS" != "200" ]]; then
  echo "FAIL: Expected /readyz to be 200 after startup, got $STATUS"
  exit 1
fi
echo "   OK: /readyz returned 200"

echo "3. Starting in-flight /slow request in background..."
(
  if curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/slow" > /tmp/slow_status.txt; then
    echo "0" > /tmp/slow_exit.txt
  else
    echo "$?" > /tmp/slow_exit.txt
  fi
) &
SLOW_CURL_PID=$!

# Give /slow a brief moment to hit the server
sleep 0.03

echo "4. Sending SIGTERM to PID $APP_PID..."
kill -TERM "$APP_PID"

# Give the signal handler a brief moment to react
sleep 0.02

# Verify both the server and curl connection are still active after SIGTERM
if ! kill -0 "$APP_PID" 2>/dev/null; then
  echo "FAIL: Server exited immediately on SIGTERM without waiting for in-flight request"
  exit 1
fi
if ! kill -0 "$SLOW_CURL_PID" 2>/dev/null; then
  echo "FAIL: /slow curl already finished before shutdown check ran"
  exit 1
fi
echo "   OK: Server and /slow curl connection are still active during shutdown"

echo "5. Curling /readyz during drain window (expecting 503)"
DRAIN_STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/readyz" || true)
if [[ "$DRAIN_STATUS" != "503" ]]; then
  echo "FAIL: Expected /readyz to return 503 during shutdown, got $DRAIN_STATUS"
  exit 1
fi
echo "   OK: /readyz returned 503 during shutdown"

echo "6. Waiting for in-flight /slow curl to complete (expecting exit 0 and HTTP 200)..."
wait "$SLOW_CURL_PID"
SLOW_EXIT=$(cat /tmp/slow_exit.txt)
SLOW_STATUS=$(cat /tmp/slow_status.txt)

if [[ "$SLOW_EXIT" != "0" ]]; then
  echo "FAIL: In-flight /slow connection broke during shutdown (curl exit code: $SLOW_EXIT)"
  exit 1
fi
if [[ "$SLOW_STATUS" != "200" ]]; then
  echo "FAIL: Expected in-flight /slow to return 200, got $SLOW_STATUS"
  exit 1
fi
echo "   OK: In-flight /slow connection stayed open and returned 200"

echo "7. Waiting for app process to exit cleanly..."
wait "$APP_PID"
EXIT_CODE=$?
unset APP_PID

if [[ "$EXIT_CODE" -ne 0 ]]; then
  echo "FAIL: App exited with non-zero status $EXIT_CODE"
  exit 1
fi
echo "   OK: App exited with code 0"

echo "8. Curling /readyz after shutdown (expecting connection failure)..."
if curl -s --max-time 1 "$BASE_URL/readyz" >/dev/null 2>&1; then
  echo "FAIL: Server is still accepting connections after shutdown"
  exit 1
fi
echo "   OK: Connection refused as expected"

echo "SUCCESS: All graceful shutdown checks passed!"
