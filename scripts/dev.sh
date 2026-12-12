#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${NOTI_DEV_ENV:-$ROOT/.env.local}"
PID_FILE="/tmp/opencode/noti-dev.pid"
LOG_FILE="/tmp/opencode/noti-dev.log"

port_of() {
    local addr="${NOTI_HTTP_ADDR:-:8080}"
    echo "${addr##*:}"
}

ensure_env_file() {
    if [ -f "$ENV_FILE" ]; then
        return
    fi
    local secret
    secret="$(openssl rand -hex 32)"
    {
        echo 'NOTI_DATABASE_URL="postgres:///noti_dev?host=/var/run/postgresql"'
        echo 'NOTI_ENV=dev'
        echo "NOTI_SAT_SECRET=$secret"
        echo 'NOTI_LOG_LEVEL=debug'
        echo 'NOTI_HTTP_ADDR=:8080'
    } > "$ENV_FILE"
    echo "Created $ENV_FILE"
}

load_env() {
    set -a
    . "$ENV_FILE"
    set +a
}

server_pid() {
    local port pid
    port="$(port_of)"
    pid="$(ss -ltnp 2>/dev/null | grep ":$port " | grep -o 'pid=[0-9]*' | head -1 | cut -d= -f2 || true)"
    echo "${pid:-}"
}

stop_server() {
    local pid waited
    pid="$(server_pid)"
    if [ -z "$pid" ]; then
        rm -f "$PID_FILE"
        echo "Server is stopped."
        return
    fi
    kill "$pid"
    waited=0
    while kill -0 "$pid" 2>/dev/null && [ "$waited" -lt 50 ]; do
        sleep 0.1
        waited=$((waited + 1))
    done
    rm -f "$PID_FILE"
    echo "Stopped server (PID $pid)."
}

ensure_database() {
    local url="${NOTI_DATABASE_URL:-}"
    local db=""
    if [ -n "$url" ]; then
        db="${url%%\?*}"
        db="${db##*/}"
    fi
    [ -n "$db" ] || return 0
    if psql "$url" -tAc 'select 1' >/dev/null 2>&1; then
        return 0
    fi
    createdb "$db"
    echo "Created database $db."
}

build_all() {
    pnpm --filter control-plane build
    rm -rf "$ROOT/server/internal/adminui/dist/assets" "$ROOT/server/internal/adminui/dist/index.html"
    cp -R "$ROOT/packages/control-plane/dist/"* "$ROOT/server/internal/adminui/dist/"
    (cd "$ROOT/server" && go build -mod=vendor -o noti ./cmd/noti)
    echo "Build complete."
}

append_env() {
    echo "$1=$2" >> "$ENV_FILE"
    export "$1=$2"
}

ensure_keys() {
    local binary="$ROOT/server/noti"
    if [ -z "${NOTI_ADMIN_KEY:-}" ]; then
        local admin_key
        admin_key="$("$binary" admin create --name dev --scope full)"
        append_env NOTI_ADMIN_KEY "$admin_key"
        echo "Created admin key and stored it in $ENV_FILE"
    fi
    if [ -z "${NOTI_API_KEY:-}" ]; then
        if ! "$binary" project list | awk 'NR>1 {print $1}' | grep -qx dev; then
            "$binary" project create --slug dev --name "Dev App" >/dev/null
        fi
        local api_key
        api_key="$("$binary" key create --project dev --name dev)"
        append_env NOTI_API_KEY "$api_key"
        echo "Created API key and stored it in $ENV_FILE"
    fi
}

start_server() {
    local port pid tries
    mkdir -p "$(dirname "$LOG_FILE")"
    "$ROOT/server/noti" migrate
    ensure_keys
    stop_server
    setsid nohup "$ROOT/server/noti" serve >> "$LOG_FILE" 2>&1 < /dev/null &
    port="$(port_of)"
    pid=""
    tries=0
    while [ "$tries" -lt 100 ]; do
        pid="$(server_pid)"
        if [ -n "$pid" ] && curl -fsS "http://127.0.0.1:$port/admin/" >/dev/null 2>&1; then
            break
        fi
        sleep 0.1
        tries=$((tries + 1))
    done
    if [ -z "$pid" ] || ! curl -fsS "http://127.0.0.1:$port/admin/" >/dev/null 2>&1; then
        echo "Server did not start. See $LOG_FILE" >&2
        tail -20 "$LOG_FILE" >&2 || true
        exit 1
    fi
    echo "$pid" > "$PID_FILE"
    echo "Server running (PID $pid)."
    echo "Admin panel: http://127.0.0.1:$port/admin/"
    echo "Admin key: ${NOTI_ADMIN_KEY:-}"
    echo "API key: ${NOTI_API_KEY:-}"
    echo "Logs: $LOG_FILE"
}

show_status() {
    local port code pid
    port="$(port_of)"
    pid="$(server_pid)"
    code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/admin/" || true)"
    if [ -n "$pid" ]; then
        echo "Running (PID $pid). /admin/ returns $code."
    else
        echo "Stopped. /admin/ returns ${code:-no response}."
    fi
}

main() {
    ensure_env_file
    load_env
    case "${1:-full}" in
        full)
            ensure_database
            build_all
            start_server
            ;;
        restart)
            ensure_database
            start_server
            ;;
        stop)
            stop_server
            ;;
        status)
            show_status
            ;;
        *)
            echo "Usage: scripts/dev.sh [full|restart|stop|status]" >&2
            exit 2
            ;;
    esac
}

main "$@"
