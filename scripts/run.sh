#!/bin/bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
run_dir="$(mktemp -d)"
trap 'rm -f -- "$run_dir/prices-api"' EXIT
go build -o "$run_dir/prices-api" .

nohup "$run_dir/prices-api" >"$run_dir/server.log" 2>&1 </dev/null &
pid=$!

for ((attempt = 0; attempt < 50; attempt++)); do
    if ! kill -0 "$pid" 2>/dev/null; then
        cat "$run_dir/server.log" >&2
        exit 1
    fi
    if grep -Fq 'listening on 127.0.0.1:8080' "$run_dir/server.log"; then
        printf 'Сервер запущен: PID %s, журнал %s\n' "$pid" "$run_dir/server.log"
        exit 0
    fi
    sleep 0.1
done

kill "$pid" 2>/dev/null || true
printf 'Сервер не запустился. Журнал: %s\n' "$run_dir/server.log" >&2
exit 1