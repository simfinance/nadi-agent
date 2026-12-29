#!/usr/bin/env bash

set -Eeuo pipefail

REPOSITORY_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALLER_PATH="${REPOSITORY_ROOT}/install.sh"
TEST_ROOT="$(mktemp -d)"
MOCK_BIN="${TEST_ROOT}/mock-bin"
FAILURE_MARKER="${TEST_ROOT}/central-unavailable"
INSTALL_ROOT="/opt/nadi"
BINARY_PATH="${INSTALL_ROOT}/bin/nadi-agent"
CONFIG_FILE="/etc/nadi/agent.env"
STATE_ROOT="/var/lib/nadi"
SERVICE_FILE="/etc/systemd/system/nadi-agent.service"

fail()
{
    printf '[installer-host-smoke] ERROR: %s\n' "$*" >&2
    exit 1
}

cleanup()
{
    systemctl disable --now nadi-agent >/dev/null 2>&1 || true
    rm -f "${SERVICE_FILE}" "${BINARY_PATH}" "${BINARY_PATH}.new"
    systemctl daemon-reload >/dev/null 2>&1 || true
    rm -rf /opt/nadi /etc/nadi /var/lib/nadi /var/log/nadi

    if id nadi-agent >/dev/null 2>&1; then
        userdel nadi-agent >/dev/null 2>&1 || true
    fi

    if getent group nadi-agent >/dev/null 2>&1; then
        groupdel nadi-agent >/dev/null 2>&1 || true
    fi

    rm -rf "${TEST_ROOT}"
}

assert()
{
    if ! "$@"; then
        fail "Assertion failed: $*"
    fi
}

run_installer()
{
    local version="$1"
    local mode="$2"

    export NADI_TEST_VERSION="${version}"
    bash "${INSTALLER_PATH}" "${mode}"
}

if [[ "${EUID}" -ne 0 ]]; then
    fail "Run this test as root."
fi

if [[ ! -d /run/systemd/system ]] || ! command -v systemctl >/dev/null 2>&1; then
    fail "This test requires a running systemd host."
fi

if [[ ! -f "${INSTALLER_PATH}" ]]; then
    fail "Installer not found: ${INSTALLER_PATH}"
fi

if id nadi-agent >/dev/null 2>&1 || getent group nadi-agent >/dev/null 2>&1; then
    fail "The nadi-agent account already exists; refusing to modify a non-disposable host."
fi

if [[ -e "${INSTALL_ROOT}" || -e /etc/nadi || -e "${STATE_ROOT}" || -e "${SERVICE_FILE}" ]]; then
    fail "NADI Agent paths already exist; refusing to modify a non-disposable host."
fi

trap cleanup EXIT

mkdir -p "${MOCK_BIN}"

cat > "${MOCK_BIN}/curl" <<'CURL'
#!/usr/bin/env bash

set -Eeuo pipefail

output_path=""
url=""

while [[ "$#" -gt 0 ]]; do
    case "$1" in
        --output)
            output_path="$2"
            shift 2
            ;;
        https://*)
            url="$1"
            shift
            ;;
        *)
            shift
            ;;
    esac
done

if [[ -z "${output_path}" || -z "${url}" ]]; then
    printf 'Unexpected mock curl arguments.\n' >&2
    exit 2
fi

if [[ "${url}" == */nadi-agent-linux-* ]]; then
    cat > "${output_path}" <<'BINARY'
#!/usr/bin/env bash

set -Eeuo pipefail

if [[ "${1:-}" == "--version" ]]; then
    printf 'NADI Agent VERSION_PLACEHOLDER\n'
    exit 0
fi

if [[ "${1:-}" == "--enroll" ]]; then
    if [[ -f "FAILURE_MARKER_PLACEHOLDER" ]]; then
        exit 1
    fi

    exit 0
fi

while true; do
    sleep 2
done
BINARY

    sed -i "s|VERSION_PLACEHOLDER|${NADI_TEST_VERSION}|g" "${output_path}"
    sed -i "s|FAILURE_MARKER_PLACEHOLDER|${NADI_TEST_FAILURE_MARKER}|g" "${output_path}"
    chmod 0755 "${output_path}"
    exit 0
fi

if [[ "${url}" == */SHA256SUMS ]]; then
    binary_path="$(dirname "${output_path}")/$(basename "${url%/SHA256SUMS}")"
    binary_path="$(dirname "${output_path}")/nadi-agent-linux-amd64"

    if [[ ! -f "${binary_path}" ]]; then
        printf 'Mock release binary is missing.\n' >&2
        exit 2
    fi

    (cd "$(dirname "${binary_path}")" && sha256sum "$(basename "${binary_path}")") > "${output_path}"
    exit 0
fi

printf 'Unexpected mock URL: %s\n' "${url}" >&2
exit 2
CURL

chmod 0755 "${MOCK_BIN}/curl"
export PATH="${MOCK_BIN}:${PATH}"
export NADI_TEST_FAILURE_MARKER="${FAILURE_MARKER}"

printf '[installer-host-smoke] Fresh install on %s\n' "$(uname -m)"
run_installer "host-smoke-v1" "install"

assert test -x "${BINARY_PATH}"
assert test "$("${BINARY_PATH}" --version)" = "NADI Agent host-smoke-v1"
assert systemctl is-active --quiet nadi-agent
assert grep -Fqx 'User=nadi-agent' "${SERVICE_FILE}"
assert grep -Fqx 'ExecStartPre=/opt/nadi/bin/nadi-agent --enroll' "${SERVICE_FILE}"

printf 'CUSTOM_HOST_SMOKE_SETTING=preserve-me\n' >> "${CONFIG_FILE}"
printf 'host-smoke-identity\n' > "${STATE_ROOT}/state/identity.json"
printf 'host-smoke-spool\n' > "${STATE_ROOT}/spool/batch.json"
chown -R nadi-agent:nadi-agent "${STATE_ROOT}"

printf '[installer-host-smoke] Update and preserve state\n'
run_installer "host-smoke-v2" "--update"

assert test "$("${BINARY_PATH}" --version)" = "NADI Agent host-smoke-v2"
assert systemctl is-active --quiet nadi-agent
assert grep -Fqx 'CUSTOM_HOST_SMOKE_SETTING=preserve-me' "${CONFIG_FILE}"
assert grep -Fqx 'host-smoke-identity' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'host-smoke-spool' "${STATE_ROOT}/spool/batch.json"

printf '[installer-host-smoke] Simulate Central enrollment outage\n'
touch "${FAILURE_MARKER}"

if ! output="$(run_installer "host-smoke-v3" "--update" 2>&1)"; then
    printf '%s\n' "${output}" >&2
    fail "Installer should complete local update when enrollment is temporarily unavailable."
fi

if [[ "${output}" != *"The service could not start immediately"* ]]; then
    printf '%s\n' "${output}" >&2
    fail "Installer did not report the simulated enrollment outage."
fi

assert test "$("${BINARY_PATH}" --version)" = "NADI Agent host-smoke-v3"

for attempt in {1..15}; do
    if ! systemctl is-active --quiet nadi-agent; then
        break
    fi

    sleep 1
done

if systemctl is-active --quiet nadi-agent; then
    fail "Service unexpectedly remained active while enrollment was failing."
fi

printf '[installer-host-smoke] Recover after Central becomes available\n'
rm -f "${FAILURE_MARKER}"
systemctl reset-failed nadi-agent >/dev/null 2>&1 || true
run_installer "host-smoke-v4" "--update"

assert test "$("${BINARY_PATH}" --version)" = "NADI Agent host-smoke-v4"
assert systemctl is-active --quiet nadi-agent
assert grep -Fqx 'CUSTOM_HOST_SMOKE_SETTING=preserve-me' "${CONFIG_FILE}"
assert grep -Fqx 'host-smoke-identity' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'host-smoke-spool' "${STATE_ROOT}/spool/batch.json"

printf '[installer-host-smoke] Uninstall and verify retained data\n'
run_installer "" "--uninstall"

assert test ! -e "${BINARY_PATH}"
assert test ! -e "${SERVICE_FILE}"
assert test -f "${CONFIG_FILE}"
assert test -f "${STATE_ROOT}/state/identity.json"
assert test -f "${STATE_ROOT}/spool/batch.json"
assert grep -Fqx 'host-smoke-identity' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'host-smoke-spool' "${STATE_ROOT}/spool/batch.json"

printf '[installer-host-smoke] All systemd host lifecycle checks passed.\n'
