#!/usr/bin/env bash
# Network-fault test for docs/install.sh (DIB-3310).
#
# The installer used to hang forever when a download stalled, and its error
# never said which step had failed. This runs the real script against a local
# server that misbehaves on purpose (fault_server.py) and asserts that each
# fault either recovers through a retry or fails quickly with the step, the URL
# and the manual-install link.
#
# Runs offline in a few seconds: python3 and curl, no docker, no network. The
# archive is a stand-in built here; nothing touches ~/.local/bin or shell rc
# files (HOME and DIBBLA_INSTALL_DIR point into a temp dir).
#
# Usage: ./scripts/e2e/install-network-faults.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
INSTALLER="$ROOT/docs/install.sh"
WORK="$(mktemp -d)"
SERVER_PID=""
cleanup() {
    [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT

pass() { printf '  \033[0;32m✓\033[0m %s\n' "$1"; }
fail() { printf '  \033[0;31m✗\033[0m %s\n' "$1" >&2; FAILED=1; }
FAILED=0

case "$(uname -s)" in Linux*) OS=linux ;; Darwin*) OS=darwin ;; *) echo "unsupported OS"; exit 1 ;; esac
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; arm64|aarch64) ARCH=arm64 ;; *) echo "unsupported arch"; exit 1 ;; esac
VERSION=9.9.9
ARCHIVE="dibbla_${VERSION}_${OS}_${ARCH}.tar.gz"

# --- fixture: what install.dibbla.com serves ------------------------------
SITE="$WORK/site"
mkdir -p "$SITE/latest" "$WORK/pkg"
printf '#!/bin/sh\necho "dibbla version %s"\n' "$VERSION" > "$WORK/pkg/dibbla"
chmod +x "$WORK/pkg/dibbla"
# Pad the archive so a trickled or half-sent transfer is meaningfully long.
head -c 200000 /dev/urandom > "$WORK/pkg/padding"
tar -czf "$SITE/latest/$ARCHIVE" -C "$WORK/pkg" dibbla padding
printf '{\n  "tag_name": "v%s"\n}\n' "$VERSION" > "$SITE/latest.json"
if command -v sha256sum >/dev/null 2>&1; then
    sum=$(sha256sum "$SITE/latest/$ARCHIVE" | cut -d' ' -f1)
else
    sum=$(shasum -a 256 "$SITE/latest/$ARCHIVE" | cut -d' ' -f1)
fi
printf '%s  %s\n' "$sum" "$ARCHIVE" > "$SITE/checksums.txt"

PORT=$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
python3 -I "$ROOT/scripts/e2e/fault_server.py" "$SITE" "$PORT" &
SERVER_PID=$!
for _ in $(seq 50); do
    curl -fsS -o /dev/null "http://127.0.0.1:$PORT/ok/latest.json" 2>/dev/null && break
    sleep 0.1
done

# A closed port, for "nothing is listening".
DEAD_PORT=$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')

# run <name> <base-url> -> sets OUT, RC, SECS
run() {
    local home="$WORK/home-$1"
    mkdir -p "$home"
    local start=$SECONDS
    RC=0
    OUT=$(env -i PATH="/usr/bin:/bin:/usr/sbin:/sbin" HOME="$home" SHELL=/bin/sh \
        DIBBLA_INSTALL_BASE_URL="$2" \
        DIBBLA_INSTALL_DIR="$home/bin" \
        DIBBLA_SKIP_PATH_SETUP=1 DIBBLA_INSTALLER_FORCE=1 \
        DIBBLA_INSTALL_CONNECT_TIMEOUT=2 DIBBLA_INSTALL_STALL_SECONDS=3 \
        DIBBLA_INSTALL_ARCHIVE_MAX_TIME=20 DIBBLA_INSTALL_RETRIES=1 \
        timeout 60 sh "$INSTALLER" 2>&1) || RC=$?
    SECS=$((SECONDS - start))
    INSTALLED="$home/bin/dibbla"
}

expect_ok() {
    run "$1" "$2"
    if [ "$RC" -eq 0 ] && [ -x "$INSTALLED" ] && "$INSTALLED" | grep -q "$VERSION"; then
        pass "$1: installed (${SECS}s)"
    else
        fail "$1: expected a successful install, got rc=$RC"; printf '%s\n' "$OUT" >&2
    fi
}

# expect_fail <name> <base-url> <step text> <url text> <max seconds>
expect_fail() {
    run "$1" "$2"
    local ok=1
    [ "$RC" -ne 0 ] && [ "$RC" -ne 124 ] || { ok=0; fail "$1: expected a clean failure, got rc=$RC (124 = hung until timeout)"; }
    [ ! -e "$INSTALLED" ] || { ok=0; fail "$1: a binary was installed anyway"; }
    for want in "$3" "$4" "docs.dibbla.com/install/#install-manually"; do
        printf '%s' "$OUT" | grep -qF "$want" || { ok=0; fail "$1: output lacks '$want'"; }
    done
    [ "$SECS" -le "$5" ] || { ok=0; fail "$1: took ${SECS}s, limit $5s"; }
    if [ "$ok" = 1 ]; then pass "$1: failed in ${SECS}s naming the step and URL"; else printf '%s\n' "$OUT" >&2; fi
}

B="http://127.0.0.1:$PORT"
echo "==> install.sh under network faults (curl $(curl --version | head -n1 | cut -d' ' -f2))"
expect_ok   "normal server"                     "$B/ok"
expect_ok   "503 once on every file (retried)"  "$B/flaky"
if curl --retry-all-errors --version >/dev/null 2>&1; then
    expect_ok "archive cut off halfway (retried)" "$B/drop"
fi
expect_fail "latest.json stalls forever"   "$B/stall"   "fetching the latest version" "$B/stall/latest.json"        20
expect_fail "archive trickles at 10 B/s"   "$B/trickle" "downloading $ARCHIVE"        "$B/trickle/latest/$ARCHIVE"  30
expect_fail "archive missing (404)"        "$B/missing" "downloading $ARCHIVE"        "$B/missing/latest/$ARCHIVE"  20
expect_fail "nothing listening"            "http://127.0.0.1:$DEAD_PORT" "fetching the latest version" "127.0.0.1:$DEAD_PORT/latest.json" 20

exit "$FAILED"
