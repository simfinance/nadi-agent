#!/usr/bin/env bash

set -Eeuo pipefail

REPOSITORY_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALLER_PATH="${REPOSITORY_ROOT}/install.sh"
TEST_ROOT="$(mktemp -d)"

cleanup()
{
    rm -rf "${TEST_ROOT}"
}

trap cleanup EXIT

if [[ ! -f "${INSTALLER_PATH}" ]]; then
    printf 'Installer not found: %s\n' "${INSTALLER_PATH}" >&2
    exit 1
fi

# Load installer functions without executing its main entry point.
source <(sed '$d' "${INSTALLER_PATH}")

INSTALL_ROOT="${TEST_ROOT}/opt/nadi"
BINARY_PATH="${INSTALL_ROOT}/bin/nadi-agent"
RELEASE_BASE_URL="https://example.invalid/releases/latest/download"
ARCH="amd64"
CHECKSUM_MODE="valid"
BINARY_MODE="valid"
BINARY_VERSION="installer-test"

# The GitHub-hosted runner is not root; ignore ownership flags in this isolated temp directory.
install()
{
    local -a arguments=()

    while [[ "$#" -gt 0 ]]; do
        case "$1" in
            -o|-g)
                shift 2
                ;;
            /var/log/nadi)
                arguments+=("${TEST_ROOT}/var/log/nadi")
                shift
                ;;
            *)
                arguments+=("$1")
                shift
                ;;
        esac
    done

    command install "${arguments[@]}"
}

curl()
{
    local output_path=""
    local url=""
    local argument

    while [[ "$#" -gt 0 ]]; do
        argument="$1"

        case "${argument}" in
            --output)
                output_path="$2"
                shift 2
                ;;
            https://*)
                url="${argument}"
                shift
                ;;
            *)
                shift
                ;;
        esac
    done

    if [[ -z "${output_path}" || -z "${url}" ]]; then
        printf 'Mock curl received an unexpected argument list.\n' >&2
        return 2
    fi

    if [[ "${url}" == */nadi-agent-linux-amd64 ]]; then
        if [[ "${BINARY_MODE}" == "valid" ]]; then
            cat > "${output_path}" <<'BINARY'
#!/usr/bin/env bash

if [[ "${1:-}" == "--version" ]]; then
    printf 'NADI Agent VERSION_PLACEHOLDER\n'
    exit 0
fi

exit 0
BINARY
            sed -i "s/VERSION_PLACEHOLDER/${BINARY_VERSION}/" "${output_path}"
        else
            cat > "${output_path}" <<'BINARY'
#!/usr/bin/env bash

exit 1
BINARY
        fi

        chmod 0755 "${output_path}"
        return 0
    fi

    if [[ "${url}" == */SHA256SUMS ]]; then
        local binary_path
        binary_path="$(dirname "${output_path}")/nadi-agent-linux-amd64"

        case "${CHECKSUM_MODE}" in
            valid)
                (cd "$(dirname "${binary_path}")" && sha256sum "$(basename "${binary_path}")") > "${output_path}"
                ;;
            invalid)
                printf '%064d  nadi-agent-linux-amd64\n' 0 > "${output_path}"
                ;;
            missing)
                printf '%064d  another-binary\n' 0 > "${output_path}"
                ;;
            *)
                printf 'Unknown checksum test mode: %s\n' "${CHECKSUM_MODE}" >&2
                return 2
                ;;
        esac

        return 0
    fi

    printf 'Unexpected mock URL: %s\n' "${url}" >&2
    return 2
}

assert()
{
    if ! "$@"; then
        printf 'Assertion failed: %s\n' "$*" >&2
        exit 1
    fi
}

NADI_AGENT_VERSION=""
configure_release_url
assert test "${RELEASE_BASE_URL}" = "https://github.com/simfinance/nadi-agent/releases/latest/download"

NADI_AGENT_VERSION="v1.2.3-rc.1"
configure_release_url
assert test "${RELEASE_BASE_URL}" = "https://github.com/simfinance/nadi-agent/releases/download/v1.2.3-rc.1"

NADI_AGENT_VERSION=""
RELEASE_BASE_URL="https://example.invalid/releases/latest/download"

assert_fails_without_installing()
{
    local expected_message="$1"

    if output="$(download_release 2>&1)"; then
        printf 'Expected download_release to fail.\n' >&2
        exit 1
    fi

    if [[ "${output}" != *"${expected_message}"* ]]; then
        printf 'Expected error "%s", received:\n%s\n' "${expected_message}" "${output}" >&2
        exit 1
    fi

    assert test ! -e "${INSTALL_ROOT}"
}

# A valid binary and matching checksum are installed into the configured root.
download_release

assert test -x "${BINARY_PATH}"
assert test "$("${BINARY_PATH}" --version)" = "NADI Agent installer-test"

# A checksum mismatch must stop before creating the installation directory.
rm -rf "${INSTALL_ROOT}"
CHECKSUM_MODE="invalid"
assert_fails_without_installing "SHA-256 verification failed"

# A checksum file without the selected architecture must also stop cleanly.
CHECKSUM_MODE="missing"
assert_fails_without_installing "does not contain nadi-agent-linux-amd64"

# A binary that cannot execute its version check must not be installed.
CHECKSUM_MODE="valid"
BINARY_MODE="invalid"
assert_fails_without_installing "did not pass its version check"

# Verify installation order without changing the host running the test.
EVENTS="${TEST_ROOT}/events"

require_root()
{
    printf 'root\n' >> "${EVENTS}"
}

detect_platform()
{
    ARCH="amd64"
    printf 'platform\n' >> "${EVENTS}"
}

# Preserve the real downloader before replacing it with the install-order mock.
eval "$(declare -f download_release | sed '1s/download_release/download_release_real/')"
download_release()
{
    printf 'download\n' >> "${EVENTS}"
}

ensure_runtime_account()
{
    printf 'account\n' >> "${EVENTS}"
}

# Preserve the real service writer before replacing it for install-order assertions.
eval "$(declare -f install_service | sed '1s/install_service/install_service_real/')"
eval "$(declare -f prepare_directories | sed '1s/prepare_directories/prepare_directories_real/')"

prepare_directories()
{
    printf 'directories\n' >> "${EVENTS}"
}

install_service()
{
    printf 'service\n' >> "${EVENTS}"
}

install_or_update

EXPECTED_EVENTS="${TEST_ROOT}/expected"
printf 'root\nplatform\ndownload\naccount\ndirectories\nservice\n' > "${EXPECTED_EVENTS}"

assert diff -u "${EXPECTED_EVENTS}" "${EVENTS}"

# Exercise the real systemd unit writer with a temporary service path.
SERVICE_FILE="${TEST_ROOT}/systemd/nadi-agent.service"
SERVICE_NAME="nadi-agent"
SYSTEMCTL_EVENTS="${TEST_ROOT}/systemctl-events"
mkdir -p "$(dirname "${SERVICE_FILE}")"

SYSTEMCTL_RESTART_FAIL="false"

systemctl()
{
    printf '%s\n' "$*" >> "${SYSTEMCTL_EVENTS}"

    if [[ "$1" == "restart" && "${SYSTEMCTL_RESTART_FAIL}" == "true" ]]; then
        return 1
    fi
}

# Ownership changes are host-level operations; keep this test isolated and non-root.
chown()
{
    :
}

install_service_real

assert grep -Fqx 'User=nadi-agent' "${SERVICE_FILE}"
assert grep -Fqx 'Group=nadi-agent' "${SERVICE_FILE}"
assert grep -Fqx 'ExecStartPre=/opt/nadi/bin/nadi-agent --enroll' "${SERVICE_FILE}"
assert grep -Fqx 'ExecStart=/opt/nadi/bin/nadi-agent' "${SERVICE_FILE}"
assert grep -Fqx 'RestartSec=15s' "${SERVICE_FILE}"
assert grep -Fqx 'ReadWritePaths=/var/lib/nadi/state /var/lib/nadi/spool /var/log/nadi' "${SERVICE_FILE}"
assert grep -Fqx 'daemon-reload' "${SYSTEMCTL_EVENTS}"
assert grep -Fqx 'enable nadi-agent' "${SYSTEMCTL_EVENTS}"
assert grep -Fqx 'restart nadi-agent' "${SYSTEMCTL_EVENTS}"

# A temporary Central outage must not make service installation fail.
SYSTEMCTL_RESTART_FAIL="true"

if ! install_service_real > "${TEST_ROOT}/central-unavailable.log" 2>&1; then
    printf 'Service installation should tolerate an unavailable Central.\n' >&2
    exit 1
fi

assert grep -Fq 'The service could not start immediately' "${TEST_ROOT}/central-unavailable.log"
assert grep -Fq 'restart nadi-agent' "${SYSTEMCTL_EVENTS}"
SYSTEMCTL_RESTART_FAIL="false"

# Re-running directory preparation must preserve existing configuration and runtime data.
CONFIG_DIR="${TEST_ROOT}/repeat/etc/nadi"
CONFIG_FILE="${CONFIG_DIR}/agent.env"
STATE_ROOT="${TEST_ROOT}/repeat/var/lib/nadi"
mkdir -p "${CONFIG_DIR}" "${STATE_ROOT}/state" "${STATE_ROOT}/spool"
printf 'NADI_CENTRAL_URL=https://existing-central.example.test\nCUSTOM_SETTING=keep-me\n' > "${CONFIG_FILE}"
printf 'identity-preserved\n' > "${STATE_ROOT}/state/identity.json"
printf 'queued-telemetry\n' > "${STATE_ROOT}/spool/batch.json"

prepare_directories_real

assert grep -Fqx 'NADI_CENTRAL_URL=https://existing-central.example.test' "${CONFIG_FILE}"
assert grep -Fqx 'CUSTOM_SETTING=keep-me' "${CONFIG_FILE}"
assert grep -Fqx 'identity-preserved' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'queued-telemetry' "${STATE_ROOT}/spool/batch.json"
assert test -d "${STATE_ROOT}/state"
assert test -d "${STATE_ROOT}/spool"

# Updating the binary must replace it atomically without touching configuration or state.
mkdir -p "$(dirname "${BINARY_PATH}")"
cat > "${BINARY_PATH}" <<'OLD_BINARY'
#!/usr/bin/env bash

if [[ "${1:-}" == "--version" ]]; then
    printf 'NADI Agent previous-version\n'
    exit 0
fi

exit 0
OLD_BINARY
chmod 0755 "${BINARY_PATH}"

assert test "$("${BINARY_PATH}" --version)" = "NADI Agent previous-version"

BINARY_VERSION="updated-version"
CHECKSUM_MODE="valid"
BINARY_MODE="valid"
download_release_real

assert test "$("${BINARY_PATH}" --version)" = "NADI Agent updated-version"
assert test ! -e "${BINARY_PATH}.new"
assert grep -Fqx 'NADI_CENTRAL_URL=https://existing-central.example.test' "${CONFIG_FILE}"
assert grep -Fqx 'CUSTOM_SETTING=keep-me' "${CONFIG_FILE}"
assert grep -Fqx 'identity-preserved' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'queued-telemetry' "${STATE_ROOT}/spool/batch.json"

# Uninstall must remove executable/service files but retain configuration and state.
CONFIG_DIR="${TEST_ROOT}/etc/nadi"
CONFIG_FILE="${CONFIG_DIR}/agent.env"
STATE_ROOT="${TEST_ROOT}/var/lib/nadi"
mkdir -p "${CONFIG_DIR}" "${STATE_ROOT}/state" "${STATE_ROOT}/spool"
printf 'NADI_CENTRAL_URL=https://central.example.test\n' > "${CONFIG_FILE}"
printf 'identity-preserved\n' > "${STATE_ROOT}/state/identity.json"
printf 'queued-telemetry\n' > "${STATE_ROOT}/spool/batch.json"
mkdir -p "$(dirname "${BINARY_PATH}")"
printf 'binary\n' > "${BINARY_PATH}"
chmod 0755 "${BINARY_PATH}"

uninstall

assert test ! -e "${SERVICE_FILE}"
assert test ! -e "${BINARY_PATH}"
assert test -f "${CONFIG_FILE}"
assert test -f "${STATE_ROOT}/state/identity.json"
assert test -f "${STATE_ROOT}/spool/batch.json"
assert grep -Fqx 'identity-preserved' "${STATE_ROOT}/state/identity.json"
assert grep -Fqx 'queued-telemetry' "${STATE_ROOT}/spool/batch.json"

printf 'Installer smoke tests passed.\n'
