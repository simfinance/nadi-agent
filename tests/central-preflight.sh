#!/usr/bin/env bash

set -Eeuo pipefail

CENTRAL_URL="${NADI_CENTRAL_URL:-https://nadi.pesantrenalirsyad.org}"
TEMPORARY_DIRECTORY="$(mktemp -d)"

cleanup()
{
    rm -rf -- "${TEMPORARY_DIRECTORY}"
}

trap cleanup EXIT

MANIFEST_FILE="${TEMPORARY_DIRECTORY}/manifest.json"

curl \
    --fail \
    --silent \
    --show-error \
    --location \
    --connect-timeout 10 \
    --max-time 30 \
    --output "${MANIFEST_FILE}" \
    "${CENTRAL_URL%/}/api/v1/nadi/releases/manifest"

python3 - "${MANIFEST_FILE}" <<'PY'
import json
import sys

with open(sys.argv[1], "r", encoding="utf-8") as manifest_file:
    manifest = json.load(manifest_file)

if manifest.get("product") != "nadi-agent":
    raise SystemExit("Central release manifest has an unexpected product.")

if not isinstance(manifest.get("schema_version"), int):
    raise SystemExit("Central release manifest is missing schema_version.")

if not isinstance(manifest.get("protocol_version"), int):
    raise SystemExit("Central release manifest is missing protocol_version.")

artifacts = manifest.get("artifacts")
if not isinstance(artifacts, list):
    raise SystemExit("Central release manifest artifacts must be an array.")

architectures = {
    artifact.get("architecture")
    for artifact in artifacts
    if isinstance(artifact, dict)
}

missing = {"amd64", "arm64"} - architectures
if missing:
    raise SystemExit(
        "Central release manifest is missing architectures: "
        + ", ".join(sorted(missing))
    )

for artifact in artifacts:
    if not isinstance(artifact, dict):
        raise SystemExit("Central release manifest contains an invalid artifact.")

    if artifact.get("os") != "linux":
        continue

    url = artifact.get("url", "")
    if not isinstance(url, str) or not url.startswith("https://"):
        raise SystemExit("Central release artifact URL must use HTTPS.")

print("Central HTTPS preflight passed.")
print(f"Product: {manifest['product']}")
print(f"Manifest version: {manifest.get('version', 'unknown')}")
print(f"Protocol version: {manifest['protocol_version']}")
print("Architectures: amd64, arm64")
PY
