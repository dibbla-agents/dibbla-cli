#!/bin/sh
# Dibbla CLI installer for macOS and Linux
# Usage: curl https://install.dibbla.com -fsS | sh
#
# Installs to ~/.local/bin by default. Override with DIBBLA_INSTALL_DIR.
# Shell-config auto-edit can be skipped with DIBBLA_SKIP_PATH_SETUP=1.
# Prefer Homebrew instead? Run: brew tap dibbla-agents/tap && brew install dibbla

set -e

BINARY="dibbla"
INSTALL_DIR="${DIBBLA_INSTALL_DIR:-$HOME/.local/bin}"

# Every request this script makes goes to BASE_URL and nowhere else.
#
# It used to resolve the version from api.github.com and download from
# github.com. Both return 403 inside Anthropic-hosted agent sandboxes (Claude
# Cowork, Claude Code on the web) — the block is repository-scoped by Anthropic,
# not something we or a customer can allowlist away, and release assets on
# github.com additionally 302 to release-assets.githubusercontent.com, a third
# host. Dibbla's own domains are reachable from those sandboxes with no
# configuration, so the artefacts are mirrored here instead. See P-0020.
#
# DIBBLA_INSTALL_BASE_URL points the installer at a staging deploy or a test
# fixture; it is what makes the mirror verifiable before DNS moves onto it.
BASE_URL="${DIBBLA_INSTALL_BASE_URL:-https://install.dibbla.com}"
BASE_URL="${BASE_URL%/}"

# Where to send people when the script cannot finish. Every download failure
# below ends with this link, because the manual route (archive + checksums.txt
# from the same origin, verified by hand) is always available.
MANUAL_INSTALL_URL="https://docs.dibbla.com/install/#install-manually"

# Network limits for every download (DIB-3310). Before these existed a stalled
# connection hung the installer forever with no hint of which step it was on.
#   connect: give up on a host that does not answer within CONNECT_TIMEOUT s.
#   small files (latest.json, checksums.txt): whole request within STALL s.
#   archive: abort when it moves slower than 1 KB/s for STALL s, or takes
#            longer than ARCHIVE_MAX_TIME s in total. A slow-but-moving link
#            still finishes; a dead one fails in well under a minute.
# Each request is retried RETRIES times. The DIBBLA_INSTALL_* overrides exist
# for scripts/e2e/install-network-faults.sh, not for users.
CONNECT_TIMEOUT="${DIBBLA_INSTALL_CONNECT_TIMEOUT:-10}"
STALL="${DIBBLA_INSTALL_STALL_SECONDS:-30}"
ARCHIVE_MAX_TIME="${DIBBLA_INSTALL_ARCHIVE_MAX_TIME:-600}"
RETRIES="${DIBBLA_INSTALL_RETRIES:-3}"

# State shared between configure_path() and verify()
PATH_UPDATED_FILE=""
PATH_ALREADY_PATCHED=0

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

info()  { printf "${CYAN}%s${NC}\n" "$1"; }
ok()    { printf "${GREEN}%s${NC}\n" "$1"; }
warn()  { printf "${YELLOW}%s${NC}\n" "$1"; }
error() { printf "${RED}%s${NC}\n" "$1"; }

check_deps() {
    for dep in curl tar; do
        if ! command -v "$dep" >/dev/null 2>&1; then
            error "Missing required dependency: $dep"
            exit 1
        fi
    done
}

detect_os() {
    OS="$(uname -s)"
    case "$OS" in
        Linux*)  OS="linux" ;;
        Darwin*) OS="darwin" ;;
        *)       error "Unsupported OS: $OS"; exit 1 ;;
    esac
}

detect_arch() {
    ARCH="$(uname -m)"
    case "$ARCH" in
        x86_64|amd64)  ARCH="amd64" ;;
        arm64|aarch64) ARCH="arm64" ;;
        *)             error "Unsupported architecture: $ARCH"; exit 1 ;;
    esac
}

# Why a curl exit code happened, in words. Only the codes a network fault
# actually produces; anything else is reported by number.
curl_reason() {
    case "$1" in
        6)     echo "could not resolve the host name (DNS)" ;;
        7)     echo "could not connect to the server" ;;
        18|56) echo "the connection dropped before the file was complete" ;;
        22)    echo "the server answered with an HTTP error" ;;
        28)    echo "timed out: no answer, or the transfer stalled" ;;
        35|60) echo "the TLS (HTTPS) handshake failed" ;;
        *)     echo "curl exited with code $1" ;;
    esac
}

# Whether this curl can retry on every error, not just the ones it considers
# transient. --retry alone does not retry a refused connection or a transfer
# cut off halfway, which are exactly the faults a flaky network produces.
# Added in curl 7.71; older curls (macOS before 12, RHEL 8) still get --retry.
if curl --retry-all-errors --version >/dev/null 2>&1; then
    RETRY_ALL="--retry-all-errors"
else
    RETRY_ALL=""
fi

# download <step> <url> <dest> [extra curl args...]
#
# Every request the installer makes goes through here, so every one of them
# has a connect timeout, a stall limit and retries, and every failure says
# which step it was, which URL, why, and where the manual route is.
download() {
    _step="$1"
    _url="$2"
    _dest="$3"
    shift 3

    _rc=0
    # shellcheck disable=SC2086 # RETRY_ALL is empty or one flag
    curl -fsSL \
        --connect-timeout "$CONNECT_TIMEOUT" \
        --retry "$RETRIES" --retry-delay 2 $RETRY_ALL \
        "$@" \
        -o "$_dest" "$_url" || _rc=$?

    if [ "$_rc" -ne 0 ]; then
        error ""
        error "  Install failed while ${_step}."
        error "  URL:    ${_url}"
        error "  Reason: $(curl_reason "$_rc") (tried $((RETRIES + 1)) times)"
        error ""
        error "  Nothing was installed. Try again in a minute, or install manually:"
        error "  ${MANUAL_INSTALL_URL}"
        exit 1
    fi
}

get_latest_version() {
    _latest="${TMP_INSTALL_DIR}/latest.json"
    download "fetching the latest version" "${BASE_URL}/latest.json" "$_latest" \
        --max-time "$STALL"

    # Anchored on the key rather than "last quoted token on the line". The old
    # form (inherited from the GitHub API version) used a greedy `.*"` and so
    # returned whatever quoted string came LAST on the matching line — on
    # compact, single-line JSON that is the final asset's digest, giving
    # VERSION=sha256:deadbeef, which is non-empty and therefore sails past the
    # emptiness check below to die on a 404 much later. jq pretty-prints
    # latest.json today, so this was latent, but a parser that depends on the
    # producer's whitespace is a parser waiting to break.
    VERSION=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$_latest" \
        | head -n1)
    if [ -z "$VERSION" ]; then
        error "No tag_name in ${BASE_URL}/latest.json — cannot tell which version to install."
        error "Install manually instead: ${MANUAL_INSTALL_URL}"
        exit 1
    fi
    # Strip leading 'v' for the download URL
    VERSION_NUM="${VERSION#v}"
}

# Verify the downloaded archive against the mirror's checksums.txt.
#
# This is new, and it closes a real gap: until now a first install downloaded
# and extracted a binary with no verification at all. The delegation comment
# further down used to say that was unavoidable — "both things this bootstrap
# script can't do on its own" — and it was, because checksums.txt was one more
# GitHub asset behind the same 403. Now that it is served from the same origin
# as the archive, verification costs a handful of lines.
#
# Deliberately fail-closed with no opt-out: on a mismatch, on a missing entry,
# and on a machine with neither sha256sum nor shasum. A silent skip is how a
# security control turns into decoration. The package-manager installs
# (brew/apt/rpm) remain the answer for anything too minimal for either tool.
verify_checksum() {
    _archive_path="$1"
    _archive_name="$2"
    _sums="${TMP_INSTALL_DIR}/checksums.txt"

    # Fail-closed: download() exits on any failure, so nothing unverified is
    # ever extracted.
    download "fetching checksums.txt to verify the download" \
        "${BASE_URL}/checksums.txt" "$_sums" --max-time "$STALL"

    # goreleaser writes "<sha256>  <name>"; the name is occasionally prefixed
    # with "*" for binary mode.
    _expected=$(awk -v n="$_archive_name" '{ sub(/^\*/, "", $2); if ($2 == n) { print $1; exit } }' "$_sums")
    if [ -z "$_expected" ]; then
        error "checksums.txt has no entry for ${_archive_name} — refusing to install unverified."
        exit 1
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        _actual=$(sha256sum "$_archive_path" | cut -d' ' -f1)
    elif command -v shasum >/dev/null 2>&1; then
        _actual=$(shasum -a 256 "$_archive_path" | cut -d' ' -f1)
    else
        error "Neither sha256sum nor shasum is available — cannot verify the download."
        error "Install one, or use a package manager: brew tap dibbla-agents/tap && brew install dibbla"
        exit 1
    fi

    if [ "$_expected" != "$_actual" ]; then
        error "Checksum mismatch for ${_archive_name}!"
        error "  expected ${_expected}"
        error "  actual   ${_actual}"
        error "Refusing to install. Nothing was written to ${INSTALL_DIR}."
        exit 1
    fi

    ok "  Verified SHA-256."
}

install_dibbla() {
    TMP_INSTALL_DIR=$(mktemp -d)
    trap 'rm -rf "$TMP_INSTALL_DIR"' EXIT

    info "Checking latest version..."
    get_latest_version
    ARCHIVE_NAME="${BINARY}_${VERSION_NUM}_${OS}_${ARCH}.tar.gz"
    DOWNLOAD_URL="${BASE_URL}/latest/${ARCHIVE_NAME}"

    info "Downloading ${BINARY} ${VERSION} for ${OS}/${ARCH}..."
    download "downloading ${ARCHIVE_NAME}" "$DOWNLOAD_URL" "${TMP_INSTALL_DIR}/${ARCHIVE_NAME}" \
        --speed-limit 1024 --speed-time "$STALL" --max-time "$ARCHIVE_MAX_TIME"

    info "Verifying..."
    verify_checksum "${TMP_INSTALL_DIR}/${ARCHIVE_NAME}" "$ARCHIVE_NAME"

    info "Extracting..."
    tar -xzf "${TMP_INSTALL_DIR}/${ARCHIVE_NAME}" -C "$TMP_INSTALL_DIR"

    # Make executable in the temp dir so the mv delivers a ready-to-run binary.
    chmod +x "${TMP_INSTALL_DIR}/${BINARY}"

    mkdir -p "$INSTALL_DIR"
    mv "${TMP_INSTALL_DIR}/${BINARY}" "${INSTALL_DIR}/${BINARY}"
}

# Ensure INSTALL_DIR is on PATH for future shells by appending a marked block
# to the user's shell rc file. Idempotent across re-runs (e.g. the update-dibbla
# task step). Opt out with DIBBLA_SKIP_PATH_SETUP=1.
configure_path() {
    # Already on the parent shell's PATH — no edit needed. Typical on Linux
    # desktop distros that ship ~/.local/bin in ~/.profile by default.
    case ":$PATH:" in
        *":${INSTALL_DIR}:"*) return 0 ;;
    esac

    if [ "${DIBBLA_SKIP_PATH_SETUP:-}" = "1" ]; then
        return 0
    fi

    shell_name=$(basename "${SHELL:-/bin/sh}")
    case "$shell_name" in
        zsh)
            rc_file="$HOME/.zshrc"
            path_line="export PATH=\"$INSTALL_DIR:\$PATH\""
            ;;
        bash)
            # macOS Terminal launches bash as a login shell → .bash_profile.
            # On Linux, write to .profile: login shells source it (SSH, desktop
            # session managers, `bash -l`), and most distros' default .bashrc
            # starts with `[ -z "$PS1" ] && return`, which makes an appended
            # PATH line unreachable from non-interactive contexts.
            if [ "$OS" = "darwin" ]; then
                rc_file="$HOME/.bash_profile"
            else
                rc_file="$HOME/.profile"
            fi
            path_line="export PATH=\"$INSTALL_DIR:\$PATH\""
            ;;
        fish)
            rc_file="$HOME/.config/fish/config.fish"
            path_line="fish_add_path $INSTALL_DIR"
            ;;
        *)
            rc_file="$HOME/.profile"
            path_line="export PATH=\"$INSTALL_DIR:\$PATH\""
            ;;
    esac

    mkdir -p "$(dirname "$rc_file")"
    touch "$rc_file"

    if grep -Fq ">>> dibbla installer >>>" "$rc_file" 2>/dev/null; then
        PATH_UPDATED_FILE="$rc_file"
        PATH_ALREADY_PATCHED=1
        return 0
    fi

    {
        printf '\n'
        printf '# >>> dibbla installer >>>\n'
        printf '# Added by the dibbla CLI installer. Remove this block to opt out.\n'
        printf '%s\n' "$path_line"
        printf '# <<< dibbla installer <<<\n'
    } >> "$rc_file"

    PATH_UPDATED_FILE="$rc_file"
}

verify() {
    # Prepend INSTALL_DIR to this script's PATH so our own check below is
    # trustworthy even when the parent shell doesn't have it yet.
    case ":$PATH:" in
        *":${INSTALL_DIR}:"*) ;;
        *) PATH="$INSTALL_DIR:$PATH" ;;
    esac

    if ! command -v "$BINARY" >/dev/null 2>&1; then
        error ""
        error "  dibbla installed to ${INSTALL_DIR}/${BINARY} but is not executable."
        error "  Check file permissions and try running it directly."
        exit 1
    fi

    ok ""
    ok "  dibbla ${VERSION} installed successfully!"
    ok ""

    if [ "${DIBBLA_SKIP_PATH_SETUP:-}" = "1" ]; then
        warn "  Skipped updating shell config (DIBBLA_SKIP_PATH_SETUP=1)."
        warn "  Make sure ${INSTALL_DIR} is on your PATH to use dibbla."
        printf "\n"
        return
    fi

    if [ -z "$PATH_UPDATED_FILE" ]; then
        # Already on PATH in the parent shell — nothing was edited.
        info "  Get started:"
        printf "    dibbla init\n"
        printf "\n"
        info "  Tip: teach AI coding agents about the CLI by running in your project:"
        printf "    dibbla skills install dibbla\n"
        printf "\n"
        return
    fi

    if [ "$PATH_ALREADY_PATCHED" = "1" ]; then
        info "  ${INSTALL_DIR} is already configured in ${PATH_UPDATED_FILE}."
    else
        info "  Added ${INSTALL_DIR} to PATH in ${PATH_UPDATED_FILE}."
    fi
    printf "\n"
    info "  To use dibbla in this terminal right now, run:"
    printf "    export PATH=\"%s:\$PATH\"\n" "$INSTALL_DIR"
    printf "\n"
    info "  New terminal windows will work automatically."
    printf "\n"
    info "  Tip: teach AI coding agents about the CLI by running in your project:"
    printf "    dibbla skills install dibbla\n"
    printf "\n"
}

# First tag that shipped `dibbla update` (internal/cmd/update/update.go).
# Only delegate to the existing binary's self-update when it's at least
# this version; anything older predates the command.
MIN_UPDATE_VERSION="1.2.10"

# If a working dibbla is already on PATH and is new enough to know the
# `update` subcommand (v1.2.10+), delegate to it. That path goes through
# install-method detection, so it refuses to clobber a brew/apt install —
# still the thing this bootstrap script cannot do on its own. (SHA-256
# verification used to be on that list too; since P-0020 mirrored
# checksums.txt onto the same origin as the archive, verify_checksum()
# above does it here as well.) We gate on the parsed `--version` number
# (kept in lockstep with install.ps1, which needs the version gate to
# avoid an stderr-on-Stop trap); a dev or unparseable build falls through
# to a fresh install, which is always safe.
#
# Set DIBBLA_INSTALLER_FORCE=1 to skip delegation when:
#   - the existing dibbla update is broken and you need to reinstall fresh
#   - you want to install into a different DIBBLA_INSTALL_DIR
maybe_delegate_to_update() {
    if [ "${DIBBLA_INSTALLER_FORCE:-}" = "1" ]; then
        return 0
    fi

    existing=$(command -v dibbla 2>/dev/null || true)
    if [ -z "$existing" ]; then
        return 0
    fi

    # `dibbla --version` prints "dibbla version X.Y.Z" to stdout; pull the
    # first X.Y.Z triple. Empty for a dev/unparseable build.
    ver=$("$existing" --version 2>/dev/null | sed -n 's/.*[^0-9]\([0-9]*\.[0-9]*\.[0-9]*\).*/\1/p' | head -n1)
    if [ -n "$ver" ] && [ "$(printf '%s\n%s\n' "$MIN_UPDATE_VERSION" "$ver" | sort -V | head -n1)" = "$MIN_UPDATE_VERSION" ]; then
        printf "\n"
        info "  Found existing dibbla $ver at $existing — delegating to 'dibbla update'."
        info "  (set DIBBLA_INSTALLER_FORCE=1 to reinstall from scratch instead.)"
        printf "\n"
        # Carry the override across the exec. Without this,
        # DIBBLA_INSTALL_BASE_URL=<staging> on a machine that already has
        # dibbla >= 1.2.10 silently updates from PRODUCTION instead, with no
        # warning — which would quietly invalidate exactly the pre-cutover
        # verification the override exists for.
        if [ -n "${DIBBLA_INSTALL_BASE_URL:-}" ]; then
            export DIBBLA_INSTALL_BASE_URL
        fi
        exec "$existing" update --yes
    fi
}

main() {
    printf "\n"
    info "  Dibbla CLI Installer"
    info "  --------------------"
    printf "\n"

    maybe_delegate_to_update

    check_deps
    detect_os
    detect_arch
    install_dibbla
    configure_path
    verify
}

main
