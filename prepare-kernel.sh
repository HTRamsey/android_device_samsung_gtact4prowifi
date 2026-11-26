#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

if (( $# != 4 )); then
    echo "Usage: $0 ANDROID_TOP BASE_SOURCE.zip DZH5_SOURCE_UPDATE.zip STOCK_AP.tar.md5" >&2
    exit 2
fi

top=$(realpath "$1")
base=$(realpath "$2")
update=$(realpath "$3")
ap=$(realpath "$4")
unpack="$top/system/tools/mkbootimg/unpack_bootimg.py"
target="$top/kernel/samsung/gtact4prowifi"

if [[ ! -f "$unpack" ]]; then
    echo "Cannot find the Android boot image unpacker in $top" >&2
    exit 1
fi
if [[ -e "$target" || -L "$target" ]]; then
    echo "Kernel inputs already exist at $target" >&2
    exit 1
fi

# Samsung publishes DZH5 as replacement files over the Android 15 base archive.
printf '%s  %s\n' \
    0e06f3a0d3e1645f43957d469ba4c318ebcbbebd027f95e1788e3cab58c5d668 "$base" \
    c9ff14e86e21383d1c0d1777050d2d78744ffed242254edcffcd152506e0328d "$update" |
    sha256sum --check

mkdir -p "$(dirname "$target")"
stage=$(mktemp -d "$(dirname "$target")/.gtact4prowifi.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/source" "$stage/firmware" "$stage/unpacked"
unzip -p "$base" Kernel.tar.gz | tar -xz --no-same-owner -C "$stage/source"
unzip -p "$update" T630XXSBDZH4_kernel.tar.gz |
    tar -xz --no-same-owner --strip-components=1 -C "$stage/source"
# Kbuild consumes this tree directly. Its Android.bp files define legacy
# host tools and QTI headers that would also enter the Android module graph.
touch "$stage/source/.find-ignore"
patch -s -d "$stage/source" -p1 < "$(dirname "$0")/kernel/extract-cert-boringssl.patch"
patch -s -d "$stage/source" -p1 < "$(dirname "$0")/kernel/sched-param-bionic.patch"

tar -xOf "$ap" vendor_boot.img.lz4 | lz4 -dc > "$stage/vendor_boot.img"
python3 "$unpack" --boot_img "$stage/vendor_boot.img" --out "$stage/unpacked" > /dev/null
printf '%s  %s\n' aa612a88f34e4f42fbc1f5bbf4623db6f2d56fc75355b445d9b6b5a3181dab3f "$stage/unpacked/dtb" |
    sha256sum --check
mv "$stage/unpacked/dtb" "$stage/firmware/base.dtb"
rm -r -- "$stage/unpacked" "$stage/vendor_boot.img"
mv -T -- "$stage" "$target"
trap - EXIT
echo "Prepared T630XXSBDZH5 kernel inputs in $target"
