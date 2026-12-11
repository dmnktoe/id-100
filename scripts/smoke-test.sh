#!/bin/sh
# Checks that a running instance serves its pages and built assets and keeps the
# upload and admin areas closed. Usage: smoke-test.sh http://localhost:8080

set -eu

BASE_URL="${1:?usage: smoke-test.sh <base url>}"
BODY="$(mktemp)"
ASSETS="$(mktemp)"
trap 'rm -f "$BODY" "$ASSETS"' EXIT

attempt=0
until curl -fs -o /dev/null "$BASE_URL/health"; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 30 ]; then
    echo "FAIL: $BASE_URL/health did not answer within 30 seconds"
    exit 1
  fi
  sleep 1
done

failed=0

# expect_status <path> <status> [text the body must contain]
expect_status() {
  status="$(curl -sS -o "$BODY" -w '%{http_code}' "$BASE_URL$1")"
  if [ "$status" != "$2" ]; then
    echo "FAIL: $1 answered $status, expected $2"
    failed=1
  elif [ -n "${3:-}" ] && ! grep -q -- "$3" "$BODY"; then
    echo "FAIL: $1 does not contain \"$3\""
    failed=1
  else
    echo "ok:   $1 ($status)"
  fi
}

expect_status /health 200
expect_status / 200 '/static/dist/main\.'
expect_status /id/1 200
expect_status /leitfaden 200
expect_status /datenschutz 200
expect_status /impressum 200
expect_status /werkzeug-anfordern 200
expect_status /robots.txt 200 'Sitemap:'
expect_status /sitemap.xml 200 '<urlset'
expect_status /api/stats 200
expect_status /upload 403
expect_status /admin 401

curl -sS "$BASE_URL/" | grep -oE '/static/dist/main\.[a-z0-9]+\.(css|js)' | sort -u > "$ASSETS"
if [ ! -s "$ASSETS" ]; then
  echo "FAIL: the home page references no built assets"
  failed=1
fi
while read -r asset; do
  expect_status "$asset" 200
done < "$ASSETS"

exit "$failed"
