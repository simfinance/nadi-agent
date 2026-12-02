#!/usr/bin/env bash
set -euo pipefail

usage()
{
    printf 'Usage: %s <repository-root> <channel> <s3-destination> <s3-endpoint-url>\n' "$0" >&2
}

if [ "$#" -ne 4 ]; then
    usage
    exit 2
fi

repository_root="$1"
channel="$2"
destination="$3"
endpoint_url="$4"

if [ ! -d "$repository_root" ] || [ -L "$repository_root" ]; then
    printf 'Repository root must be a regular non-symlink directory.\n' >&2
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

if ! printf '%s' "$destination" | grep -Eq '^s3://[A-Za-z0-9.-]+$'; then
    printf 'Destination must be an S3 bucket URI without a path or query parameters.\n' >&2
    exit 1
fi

if ! printf '%s' "$endpoint_url" | grep -Eq '^https://[A-Za-z0-9.-]+(:[0-9]+)?$'; then
    printf 'S3-compatible storage endpoint must be an HTTPS origin.\n' >&2
    exit 1
fi

if ! command -v aws >/dev/null 2>&1; then
    printf 'Required command is unavailable: aws\n' >&2
    exit 1
fi

channel_directory="$repository_root/dists/$channel"
package_directory="$repository_root/pool/main/n/nadi-provision-helper"

if [ ! -f "$channel_directory/InRelease" ] ||
    [ ! -f "$channel_directory/Release" ] ||
    [ ! -f "$channel_directory/Release.gpg" ] ||
    [ ! -d "$package_directory" ]; then
    printf 'Signed channel metadata or package pool is incomplete.\n' >&2
    exit 1
fi

bucket_name="${destination#s3://}"

shopt -s nullglob
package_paths=("$package_directory"/*.deb)
shopt -u nullglob

if [ "${#package_paths[@]}" -eq 0 ]; then
    printf 'No immutable helper package objects are available for publication.\n' >&2
    exit 1
fi

for package_path in "${package_paths[@]}"; do
    package_name="$(basename "$package_path")"
    object_key="apt/pool/main/n/nadi-provision-helper/$package_name"
    local_digest="$(sha256sum "$package_path" | awk '{print $1}')"

    if remote_digest="$(aws s3api head-object \
        --bucket "$bucket_name" \
        --key "$object_key" \
        --endpoint-url "$endpoint_url" \
        --query 'Metadata.sha256' \
        --output text 2>/dev/null)"; then
        if [ "$remote_digest" != "$local_digest" ]; then
            printf 'Refusing to overwrite immutable package with different bytes: %s\n' "$object_key" >&2
            exit 1
        fi
    else
        aws s3 cp "$package_path" "s3://$bucket_name/$object_key" \
            --endpoint-url "$endpoint_url" \
            --only-show-errors \
            --cache-control "public, max-age=31536000, immutable" \
            --metadata "sha256=$local_digest"
    fi
done

for architecture in amd64 arm64; do
    index_directory="$channel_directory/main/binary-$architecture"

    aws s3 cp "$index_directory" "s3://$bucket_name/apt/dists/$channel/main/binary-$architecture" \
        --recursive \
        --endpoint-url "$endpoint_url" \
        --only-show-errors \
        --exclude "by-hash/*" \
        --cache-control "public, max-age=60"

    aws s3 cp "$index_directory/by-hash" "s3://$bucket_name/apt/dists/$channel/main/binary-$architecture/by-hash" \
        --recursive \
        --endpoint-url "$endpoint_url" \
        --only-show-errors \
        --cache-control "public, max-age=31536000, immutable"
done

aws s3 cp "$channel_directory/Release" "s3://$bucket_name/apt/dists/$channel/Release" \
    --endpoint-url "$endpoint_url" \
    --only-show-errors \
    --cache-control "public, max-age=60"

aws s3 cp "$channel_directory/Release.gpg" "s3://$bucket_name/apt/dists/$channel/Release.gpg" \
    --endpoint-url "$endpoint_url" \
    --only-show-errors \
    --cache-control "public, max-age=60"

aws s3 cp "$channel_directory/InRelease" "s3://$bucket_name/apt/dists/$channel/InRelease" \
    --endpoint-url "$endpoint_url" \
    --only-show-errors \
    --cache-control "public, max-age=60"

printf 'Published signed APT channel %s to s3://%s/apt\n' "$channel" "$bucket_name"
