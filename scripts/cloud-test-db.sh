#!/usr/bin/env bash
# Starts a throwaway Postgres 17 for tests in a Claude Code cloud session and
# exports TEST_DATABASE_URL to the session. Mirrors CI's postgres service.
# Runs from the SessionStart hook in .claude/settings.json; does nothing
# outside cloud sessions (use `make test-db` on the laptop).
set -euo pipefail

[[ "${CLAUDE_CODE_REMOTE:-}" == "true" ]] || exit 0

name=ah-test-db
url="postgres://ah:ah@localhost:5432/ah_test?sslmode=disable"

# Cloud containers ship Docker but don't always start the daemon.
if ! docker info >/dev/null 2>&1 && command -v dockerd >/dev/null; then
  setsid nohup dockerd >/tmp/dockerd.log 2>&1 </dev/null &
  for _ in $(seq 1 30); do
    docker info >/dev/null 2>&1 && break
    sleep 0.5
  done
fi

if ! docker info >/dev/null 2>&1; then
  echo "cloud-test-db: docker is not available (see /tmp/dockerd.log); database tests will skip" >&2
  exit 0
fi

if ! docker ps --format '{{.Names}}' | grep -qx "$name"; then
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" -p 127.0.0.1:5432:5432 \
    -e POSTGRES_USER=ah -e POSTGRES_PASSWORD=ah -e POSTGRES_DB=ah_test \
    postgres:17 >/dev/null
fi

for _ in $(seq 1 30); do
  if docker exec "$name" pg_isready -U ah -d ah_test >/dev/null 2>&1; then
    [[ -n "${CLAUDE_ENV_FILE:-}" ]] && echo "export TEST_DATABASE_URL='$url'" >>"$CLAUDE_ENV_FILE"
    echo "cloud-test-db: ready, TEST_DATABASE_URL=$url"
    exit 0
  fi
  sleep 1
done

echo "cloud-test-db: postgres did not become ready; database tests will skip" >&2
exit 0
