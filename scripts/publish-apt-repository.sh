#!/usr/bin/env bash
set -euo pipefail

usage()
{
    printf 'Usage: %s <channel-repository-root> <pages-output-root>\n' "$0" >&2
}

if [ "$#" -ne 2 ]; then
    usage
    exit 2
fi

channel_repository_root="$1"
pages_output_root="$2"

if [ ! -d "$channel_repository_root" ] || [ -L "$channel_repository_root" ]; then
    printf 'Channel repository root must be a regular non-symlink directory.\n' >&2
    exit 1
fi

case "$pages_output_root" in
    ""|"/"|"/." )
        printf 'Pages output path is invalid.\n' >&2
        exit 1
        ;;
esac

if [ -e "$pages_output_root" ] && { [ ! -d "$pages_output_root" ] || [ -L "$pages_output_root" ]; }; then
    printf 'Pages output path must be a regular non-symlink directory.\n' >&2
    exit 1
fi

if [ -d "$pages_output_root" ] && [ -n "$(find "$pages_output_root" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
    printf 'Pages output directory must be empty.\n' >&2
    exit 1
fi

install -d -m 0755 "$pages_output_root"
repository_root="$pages_output_root/apt"
install -d -m 0755 "$repository_root/dists" "$repository_root/pool/main/n/nadi-provision-helper"

published_channel_count=0

for channel in rc stable; do
    channel_repository="$channel_repository_root/$channel/apt"

    if [ ! -d "$channel_repository/dists/$channel" ]; then
        continue
    fi

    if [ -L "$channel_repository" ] ||
        [ -L "$channel_repository/dists" ] ||
        [ -L "$channel_repository/dists/$channel" ] ||
        [ ! -f "$channel_repository/dists/$channel/InRelease" ] ||
        [ ! -f "$channel_repository/dists/$channel/Release" ] ||
        [ ! -f "$channel_repository/dists/$channel/Release.gpg" ] ||
        [ ! -d "$channel_repository/pool/main/n/nadi-provision-helper" ]; then
        printf 'Signed repository output is incomplete for channel %s.\n' "$channel" >&2
        exit 1
    fi

    if [ -n "$(find "$channel_repository" -type l -print -quit)" ]; then
        printf 'Channel repository contains a symbolic link: %s\n' "$channel" >&2
        exit 1
    fi

    cp -a "$channel_repository/dists/$channel" "$repository_root/dists/"
    cp -a "$channel_repository/pool/main/n/nadi-provision-helper/." "$repository_root/pool/main/n/nadi-provision-helper/"

    published_channel_count=$((published_channel_count + 1))
done

if [ "$published_channel_count" -eq 0 ]; then
    printf 'No signed APT channel was generated.\n' >&2
    exit 1
fi

cat > "$pages_output_root/index.html" <<'HTML'
<!doctype html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>NADI Agent APT Repository</title>
</head>
<body>
    <h1>NADI Agent APT Repository</h1>
    <p>This site serves signed NADI provisioning helper packages.</p>
    <ul>
        <li><a href="./apt/dists/rc/">Release Candidate channel</a></li>
        <li><a href="./apt/dists/stable/">Stable channel</a></li>
    </ul>
</body>
</html>
HTML

touch "$pages_output_root/.nojekyll"

site_size_bytes="$(du -sb "$pages_output_root" | awk '{print $1}')"
if [ "$site_size_bytes" -gt 900000000 ]; then
    printf 'Generated GitHub Pages site exceeds the 900 MB safety budget: %s bytes.\n' "$site_size_bytes" >&2
    exit 1
fi

printf 'Prepared GitHub Pages site with %s signed channel(s), %s bytes.\n' "$published_channel_count" "$site_size_bytes"
