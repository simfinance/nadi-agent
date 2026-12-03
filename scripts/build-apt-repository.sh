#!/usr/bin/env bash
set -euo pipefail

usage()
{
    printf 'Usage: %s <signed-package-directory> <channel> <output-directory> <archive-key-fingerprint>\n' "$0" >&2
}

if [ "$#" -ne 4 ]; then
    usage
    exit 2
fi

package_directory="$1"
channel="$2"
output_directory="$3"
archive_key_fingerprint="$4"

if [ ! -d "$package_directory" ] || [ -L "$package_directory" ]; then
    printf 'Package directory must be a regular non-symlink directory.\n' >&2
    exit 1
fi

case "$output_directory" in
    ""|"/"|"/.")
        printf 'Output directory must be a non-root path.\n' >&2
        exit 1
        ;;
esac

if [ -L "$output_directory" ] ||
    { [ -e "$output_directory" ] && [ ! -d "$output_directory" ]; }; then
    printf 'Output directory must be a regular non-symlink directory.\n' >&2
    exit 1
fi

case "$channel" in
    rc|stable)
        ;;
    *)
        printf 'Unsupported APT channel: %s\n' "$channel" >&2
        exit 1
        ;;
esac

if ! printf '%s' "$archive_key_fingerprint" | grep -Eq '^[A-Fa-f0-9]{40,64}$'; then
    printf 'Archive signing-key fingerprint is malformed.\n' >&2
    exit 1
fi

for command_name in dpkg-deb apt-ftparchive gzip sha256sum gpg; do
    if ! command -v "$command_name" >/dev/null 2>&1; then
        printf 'Required command is unavailable: %s\n' "$command_name" >&2
        exit 1
    fi
done

gpg --batch --list-secret-keys "$archive_key_fingerprint" >/dev/null 2>&1 || {
    printf 'The configured archive signing key is not available in the GPG keyring.\n' >&2
    exit 1
}

public_key="$PWD/release/public-keys/release-signing-public.pem"
if [ ! -f "$public_key" ] || [ -L "$public_key" ]; then
    printf 'Pinned NADI release public key is unavailable.\n' >&2
    exit 1
fi

temporary_directory="$(mktemp -d)"
trap 'rm -rf "$temporary_directory"' EXIT

repository_root="$output_directory/apt"

if [ -L "$repository_root" ] ||
    { [ -e "$repository_root" ] && [ ! -d "$repository_root" ]; }; then
    printf 'APT repository output must be a regular non-symlink directory.\n' >&2
    exit 1
fi

if [ -e "$repository_root" ]; then
    printf 'APT repository output already exists; refusing to delete or overwrite it.\n' >&2
    exit 1
fi

install -d -m 0755 "$repository_root/pool/main/n/nadi-provision-helper"

declare -A seen_packages
declare -A seen_versions
declare -A expected_counts

expected_counts[amd64]=0
expected_counts[arm64]=0

shopt -s nullglob
package_paths=("$package_directory"/nadi-provision-helper_*.deb)
shopt -u nullglob

if [ "${#package_paths[@]}" -eq 0 ]; then
    printf 'No helper Debian packages were provided.\n' >&2
    exit 1
fi

for package_path in "${package_paths[@]}"; do
    package_name="$(basename "$package_path")"

    if [[ ! "$package_name" =~ ^nadi-provision-helper_([0-9]+[.][0-9]+[.][0-9]+(-[0-9A-Za-z.-]+)?([+][0-9A-Za-z.-]+)?)_(amd64|arm64)[.]deb$ ]]; then
        printf 'Unexpected helper package filename: %s\n' "$package_name" >&2
        exit 1
    fi

    version="${BASH_REMATCH[1]}"
    architecture="${BASH_REMATCH[4]}"

    if [ "$channel" = "rc" ] && [[ "$version" != *-* ]]; then
        printf 'RC repository contains a stable version: %s\n' "$package_name" >&2
        exit 1
    fi

    if [ "$channel" = "stable" ] && [[ "$version" == *-* ]]; then
        printf 'Stable repository contains a prerelease version: %s\n' "$package_name" >&2
        exit 1
    fi

    package_key="$version:$architecture"
    if [ -n "${seen_packages[$package_key]:-}" ]; then
        printf 'Duplicate package version and architecture: %s\n' "$package_key" >&2
        exit 1
    fi
    seen_packages[$package_key]=1
    seen_versions[$version]=1
    expected_counts[$architecture]=$((expected_counts[$architecture] + 1))

    signature_path="$package_path.sig"
    if [ ! -f "$package_path" ] || [ -L "$package_path" ] ||
        [ ! -f "$signature_path" ] || [ -L "$signature_path" ]; then
        printf 'Package and detached signature must be regular non-symlink files: %s\n' "$package_name" >&2
        exit 1
    fi

    bash scripts/verify-helper-package-signature.sh "$public_key" "$package_path" "$signature_path"

    actual_package="$(dpkg-deb --field "$package_path" Package)"
    actual_version="$(dpkg-deb --field "$package_path" Version)"
    actual_architecture="$(dpkg-deb --field "$package_path" Architecture)"
    actual_dependencies="$(dpkg-deb --field "$package_path" Depends 2>/dev/null || true)"

    if [ "$actual_package" != "nadi-provision-helper" ] ||
        [ "$actual_version" != "$version" ] ||
        [ "$actual_architecture" != "$architecture" ] ||
        [ -n "$actual_dependencies" ]; then
        printf 'Package metadata does not match the filename or helper contract: %s\n' "$package_name" >&2
        exit 1
    fi

    dpkg-deb --contents "$package_path" > "$temporary_directory/package-contents.txt"
    if ! awk '
        {
            path = $NF

            if ($1 == "drwxr-xr-x" && $2 == "root/root") {
                if (path == "./" || path == "./usr/" || path == "./usr/libexec/" || path == "./usr/libexec/nadi/") {
                    next
                }

                invalid = 1
                next
            }

            if ($1 == "-rwxr-xr-x" && $2 == "root/root" && path == "./usr/libexec/nadi/nadi-provision") {
                file_count++
                next
            }

            invalid = 1
        }
        END {
            if (invalid || file_count != 1) {
                exit 1
            }
        }
    ' "$temporary_directory/package-contents.txt"; then
        printf 'Package contains unexpected files or helper metadata: %s\n' "$package_name" >&2
        cat "$temporary_directory/package-contents.txt" >&2
        exit 1
    fi

    control_directory="$temporary_directory/control-$version-$architecture"
    mkdir -p "$control_directory"
    dpkg-deb --control "$package_path" "$control_directory"

    control_file_count="$(find "$control_directory" -mindepth 1 -maxdepth 1 -type f | wc -l | tr -d ' ')"
    if [ "$control_file_count" -ne 1 ] || [ ! -f "$control_directory/control" ]; then
        printf 'Package contains unexpected control metadata: %s\n' "$package_name" >&2
        find "$control_directory" -mindepth 1 -maxdepth 1 -type f -printf '%f\n' >&2
        exit 1
    fi

    install -m 0644 "$package_path" "$repository_root/pool/main/n/nadi-provision-helper/$package_name"
done

for version in "${!seen_versions[@]}"; do
    for architecture in amd64 arm64; do
        package_key="$version:$architecture"
        if [ -z "${seen_packages[$package_key]:-}" ]; then
            printf 'Release version %s is missing its %s package.\n' "$version" "$architecture" >&2
            exit 1
        fi
    done
done

for architecture in amd64 arm64; do
    index_directory="$repository_root/dists/$channel/main/binary-$architecture"
    install -d -m 0755 "$index_directory"

    (
        cd "$repository_root"
        apt-ftparchive packages pool/main/n/nadi-provision-helper |
            awk -v expected_architecture="$architecture" '
                BEGIN {
                    RS = ""
                    ORS = "\n\n"
                }
                {
                    package_architecture = ""
                    line_count = split($0, lines, "\n")

                    for (line_index = 1; line_index <= line_count; line_index++) {
                        if (lines[line_index] ~ /^Architecture: /) {
                            sub(/^Architecture: /, "", lines[line_index])
                            package_architecture = lines[line_index]
                        }
                    }

                    if (package_architecture == expected_architecture) {
                        print $0
                    }
                }
            ' > "$index_directory/Packages"
    )

    gzip -n -9c "$index_directory/Packages" > "$index_directory/Packages.gz"

    package_count="$(grep -c '^Package: nadi-provision-helper$' "$index_directory/Packages" || true)"
    if [ "$package_count" -ne "${expected_counts[$architecture]}" ]; then
        printf 'APT index package count mismatch for %s.\n' "$architecture" >&2
        exit 1
    fi

    install -d -m 0755 "$index_directory/by-hash/SHA256"

    for index_file in Packages Packages.gz; do
        index_digest="$(sha256sum "$index_directory/$index_file" | awk '{print $1}')"
        install -m 0644 "$index_directory/$index_file" "$index_directory/by-hash/SHA256/$index_digest"
    done
done

release_directory="$repository_root/dists/$channel"
cat > "$temporary_directory/release.conf" <<EOF
APT::FTPArchive::Release::Origin "NADI";
APT::FTPArchive::Release::Label "NADI Agent";
APT::FTPArchive::Release::Suite "$channel";
APT::FTPArchive::Release::Codename "$channel";
APT::FTPArchive::Release::Architectures "amd64 arm64";
APT::FTPArchive::Release::Components "main";
APT::FTPArchive::Release::Description "NADI trusted provisioning helper packages";
APT::FTPArchive::Release::Acquire-By-Hash "yes";
EOF

(
    cd "$repository_root"
    apt-ftparchive -c "$temporary_directory/release.conf" release "dists/$channel" > "$release_directory/Release"
)

gpg --batch --yes --local-user "$archive_key_fingerprint" --digest-algo SHA256 \
    --clearsign --output "$release_directory/InRelease" "$release_directory/Release"

gpg --batch --yes --local-user "$archive_key_fingerprint" --digest-algo SHA256 \
    --detach-sign --output "$release_directory/Release.gpg" "$release_directory/Release"

gpg --batch --verify "$release_directory/Release.gpg" "$release_directory/Release" >/dev/null 2>&1
gpg --batch --verify "$release_directory/InRelease" >/dev/null 2>&1

printf 'APT repository generated successfully: %s\n' "$repository_root"
