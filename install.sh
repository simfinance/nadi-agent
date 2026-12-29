#!/usr/bin/env bash

set -Eeuo pipefail

REPOSITORY="simfinance/nadi-agent"
NADI_AGENT_VERSION="${NADI_AGENT_VERSION:-}"
RELEASE_BASE_URL=""
INSTALL_ROOT="/opt/nadi"
BINARY_PATH="${INSTALL_ROOT}/bin/nadi-agent"
CONFIG_DIR="/etc/nadi"
CONFIG_FILE="${CONFIG_DIR}/agent.env"
STATE_ROOT="/var/lib/nadi"
SERVICE_FILE="/etc/systemd/system/nadi-agent.service"
SERVICE_NAME="nadi-agent"



configure_release_url()
{
    if [[ -z "${NADI_AGENT_VERSION}" ]]; then
        RELEASE_BASE_URL="https://github.com/${REPOSITORY}/releases/latest/download"
        return
    fi

    if [[ ! "${NADI_AGENT_VERSION}" =~ ^v[0-9]+\\.[0-9]+\\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
        fail "Invalid NADI_AGENT_VERSION. Use a version such as v1.2.3 or v1.2.3-rc.1."
    fi

    RELEASE_BASE_URL="https://github.com/${REPOSITORY}/releases/download/${NADI_AGENT_VERSION}"
}

log()
{
    printf '[nadi-agent] %s\n' "$*"
}

warn()
{
    printf '[nadi-agent] WARNING: %s\n' "$*" >&2
}

fail()
{
    printf '[nadi-agent] ERROR: %s\n' "$*" >&2
    exit 1
}

require_root()
{
    if [[ "${EUID}" -ne 0 ]]; then
        fail "Run this installer as root, for example with sudo."
    fi
}

show_status()
{
    require_root

    if ! command -v systemctl >/dev/null 2>&1; then
        fail "systemctl is not available on this host."
    fi

    systemctl status "$SERVICE_NAME" --no-pager
}

uninstall()
{
    require_root

    if command -v systemctl >/dev/null 2>&1; then
        systemctl disable --now "$SERVICE_NAME" >/dev/null 2>&1 || true
    fi

    rm -f "$SERVICE_FILE" "$BINARY_PATH"

    if command -v systemctl >/dev/null 2>&1; then
        systemctl daemon-reload
        systemctl reset-failed "$SERVICE_NAME" >/dev/null 2>&1 || true
    fi

    log "Agent Core program files and service were removed."
    log "Configuration, identity, state, and telemetry spool were preserved."
    log "The nadi-agent system account was preserved so existing data ownership remains valid."
}

detect_platform()
{
    if [[ ! -r /etc/os-release ]]; then
        fail "Cannot identify the Linux distribution."
    fi

    . /etc/os-release

    if [[ "${ID:-}" != "ubuntu" ]]; then
        fail "Only Ubuntu Linux is currently supported. Detected: ${PRETTY_NAME:-unknown}."
    fi

    if ! command -v systemctl >/dev/null 2>&1 || [[ ! -d /run/systemd/system ]]; then
        fail "A running systemd host is required."
    fi

    case "$(uname -m)" in
        x86_64|amd64)
            ARCH="amd64"
            ;;
        aarch64|arm64)
            ARCH="arm64"
            ;;
        *)
            fail "Unsupported CPU architecture: $(uname -m). Supported architectures are AMD64 and ARM64."
            ;;
    esac
}

ensure_runtime_account()
{
    if ! getent group nadi-agent >/dev/null 2>&1; then
        groupadd --system nadi-agent
    fi

    if ! id nadi-agent >/dev/null 2>&1; then
        useradd             --system             --gid nadi-agent             --home-dir "$STATE_ROOT"             --no-create-home             --shell /usr/sbin/nologin             nadi-agent
    else
        usermod --gid nadi-agent --shell /usr/sbin/nologin nadi-agent
    fi
}

prepare_directories()
{
    install -d -o root -g root -m 0755 "$INSTALL_ROOT" "$INSTALL_ROOT/bin"
    install -d -o root -g nadi-agent -m 0750 "$CONFIG_DIR"
    install -d -o nadi-agent -g nadi-agent -m 0700         "$STATE_ROOT"         "$STATE_ROOT/state"         "$STATE_ROOT/spool"
    install -d -o root -g root -m 0755 /var/log/nadi

    if [[ ! -e "$CONFIG_FILE" ]]; then
        cat > "$CONFIG_FILE" <<'ENV'
NADI_CENTRAL_URL=https://nadi.pesantrenalirsyad.org
NADI_LOG_LEVEL=info
ENV
    fi

    chown root:nadi-agent "$CONFIG_FILE"
    chmod 0640 "$CONFIG_FILE"
}

download_release()
{
    local temporary_directory
    local asset
    local checksum_line
    local downloaded_binary

    temporary_directory="$(mktemp -d)"
    trap 'rm -rf -- "$temporary_directory"; trap - RETURN' RETURN

    asset="nadi-agent-linux-${ARCH}"
    downloaded_binary="${temporary_directory}/${asset}"

    curl         --fail         --silent         --show-error         --location         --retry 3         --retry-delay 2         --connect-timeout 10         --max-time 120         "${RELEASE_BASE_URL}/${asset}"         --output "$downloaded_binary"

    curl         --fail         --silent         --show-error         --location         --retry 3         --retry-delay 2         --connect-timeout 10         --max-time 120         "${RELEASE_BASE_URL}/SHA256SUMS"         --output "${temporary_directory}/SHA256SUMS"

    checksum_line="$(awk -v asset="$asset" '$2 == asset || $2 == "*" asset { print; exit }' "${temporary_directory}/SHA256SUMS")"

    if [[ -z "$checksum_line" ]]; then
        fail "The release checksum file does not contain ${asset}."
    fi

    if ! printf '%s\n' "$checksum_line" | (cd "$temporary_directory" && sha256sum --check --status); then
        fail "SHA-256 verification failed for ${asset}."
    fi

    if ! "$downloaded_binary" --version >/dev/null 2>&1; then
        fail "The downloaded Agent Core binary did not pass its version check."
    fi

    install -d -o root -g root -m 0755 "$INSTALL_ROOT" "$INSTALL_ROOT/bin"
    install -o root -g root -m 0755 "$downloaded_binary" "${BINARY_PATH}.new"
    mv -f "${BINARY_PATH}.new" "$BINARY_PATH"

    log "Downloaded and checksum-verified ${asset}."
}

install_service()
{
    cat > "$SERVICE_FILE" <<'UNIT'
[Unit]
Description=NADI Agent Core
Documentation=https://nadi.pesantrenalirsyad.org
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=nadi-agent
Group=nadi-agent
EnvironmentFile=-/etc/nadi/agent.env
Environment=NADI_STATE_DIR=/var/lib/nadi/state
ExecStartPre=/opt/nadi/bin/nadi-agent --enroll
ExecStart=/opt/nadi/bin/nadi-agent
Restart=on-failure
RestartSec=15s
TimeoutStopSec=30s
UMask=0077
NoNewPrivileges=true
PrivateTmp=true
PrivateDevices=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
LockPersonality=true
RestrictSUIDSGID=true
ReadWritePaths=/var/lib/nadi/state /var/lib/nadi/spool /var/log/nadi

[Install]
WantedBy=multi-user.target
UNIT

    chown root:root "$SERVICE_FILE"
    chmod 0644 "$SERVICE_FILE"

    systemctl daemon-reload
    systemctl enable "$SERVICE_NAME" >/dev/null

    if ! systemctl restart "$SERVICE_NAME"; then
        warn "The service could not start immediately. It will retry registration and startup according to systemd policy."
        warn "Inspect the service with: systemctl status nadi-agent"
        warn "Inspect logs with: journalctl -u nadi-agent -f"
    fi
}

install_or_update()
{
    require_root
    detect_platform

    for dependency in curl sha256sum awk install; do
        command -v "$dependency" >/dev/null 2>&1 || fail "Required command is missing: $dependency"
    done

    download_release
    ensure_runtime_account
    prepare_directories
    install_service

    log "Agent Core installation/update completed for Linux ${ARCH}."
    log "Central registration is performed by the service and remains pending until administrator approval."
    log "Check service status with: systemctl status nadi-agent"
    log "Follow service logs with: journalctl -u nadi-agent -f"
}

main()
{
    local command="${1:-install}"

    configure_release_url

    case "$command" in
        install|--install|update|--update)
            [[ "$#" -le 1 ]] || fail "Usage: install.sh [--install|--update|--status|--uninstall]"
            install_or_update
            ;;
        --status|status)
            [[ "$#" -le 1 ]] || fail "Usage: install.sh --status"
            show_status
            ;;
        --uninstall|uninstall)
            [[ "$#" -le 1 ]] || fail "Usage: install.sh --uninstall"
            uninstall
            ;;
        *)
            fail "Usage: install.sh [--install|--update|--status|--uninstall]"
            ;;
    esac
}

main "$@"
